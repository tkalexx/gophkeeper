// Package api реализует HTTP REST API GophKeeper.
package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/tkalexx/gophkeeper/internal/crypto"
	"github.com/tkalexx/gophkeeper/internal/domain"
	"github.com/tkalexx/gophkeeper/internal/server/auth"
	mw "github.com/tkalexx/gophkeeper/internal/server/middleware"
	"github.com/tkalexx/gophkeeper/internal/server/store"
)

// Server связывает HTTP-обработчики с auth и хранилищем.
type Server struct {
	auth  *auth.Service
	users store.UserRepository
	items store.ItemRepository
}

// New создаёт API Server.
func New(a *auth.Service, users store.UserRepository, items store.ItemRepository) *Server {
	return &Server{auth: a, users: users, items: items}
}

// Router возвращает http.Handler на стандартном ServeMux.
func (s *Server) Router() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("POST /api/v1/register", s.handleRegister)
	mux.HandleFunc("POST /api/v1/login", s.handleLogin)

	authMw := mw.Auth(s.auth)
	mux.Handle("GET /api/v1/sync", authMw(http.HandlerFunc(s.handlePull)))
	mux.Handle("POST /api/v1/sync", authMw(http.HandlerFunc(s.handlePush)))
	mux.Handle("GET /api/v1/items/{id}", authMw(http.HandlerFunc(s.handleGetItem)))
	mux.Handle("POST /api/v1/items", authMw(http.HandlerFunc(s.handleCreateItem)))
	mux.Handle("PUT /api/v1/items/{id}", authMw(http.HandlerFunc(s.handleUpdateItem)))
	mux.Handle("DELETE /api/v1/items/{id}", authMw(http.HandlerFunc(s.handleDeleteItem)))

	return withRecover(withLogging(mux))
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

func withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type credentialsRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	Salt     []byte `json:"salt,omitempty"`
}

type tokenResponse struct {
	Token string `json:"token"`
	Salt  []byte `json:"salt"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Login == "" || len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "login required; password min 8 chars")
		return
	}
	if len(req.Salt) != crypto.SaltSize {
		writeError(w, http.StatusBadRequest, "salt required (16 bytes)")
		return
	}
	hash, err := s.auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "hash failed")
		return
	}
	user := &domain.User{
		ID:           uuid.NewString(),
		Login:        req.Login,
		PasswordHash: hash,
		Salt:         append([]byte(nil), req.Salt...),
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.users.Create(r.Context(), user); err != nil {
		if errors.Is(err, domain.ErrAlreadyExists) {
			writeError(w, http.StatusConflict, "login already taken")
			return
		}
		writeError(w, http.StatusInternalServerError, "create user failed")
		return
	}
	token, err := s.auth.IssueToken(user.ID, user.Login)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "token failed")
		return
	}
	writeJSON(w, http.StatusCreated, tokenResponse{Token: token, Salt: user.Salt})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	user, err := s.users.ByLogin(r.Context(), req.Login)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err := s.auth.CheckPassword(user.PasswordHash, req.Password); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	token, err := s.auth.IssueToken(user.ID, user.Login)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "token failed")
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{Token: token, Salt: user.Salt})
}

type pullResponse struct {
	Items          []domain.VaultItem `json:"items"`
	LatestRevision int64              `json:"latest_revision"`
}

func (s *Server) handlePull(w http.ResponseWriter, r *http.Request) {
	userID, _ := mw.UserIDFromContext(r.Context())
	var since int64
	if v := r.URL.Query().Get("since"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid since")
			return
		}
		since = n
	}
	items, err := s.items.ListSince(r.Context(), userID, since)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list failed")
		return
	}
	if items == nil {
		items = []domain.VaultItem{}
	}
	latest, err := s.items.MaxRevision(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "revision failed")
		return
	}
	writeJSON(w, http.StatusOK, pullResponse{Items: items, LatestRevision: latest})
}

type pushRequest struct {
	Items []pushItem `json:"items"`
}

type pushItem struct {
	ID               string          `json:"id"`
	Type             domain.ItemType `json:"type"`
	Payload          []byte          `json:"payload"`
	Nonce            []byte          `json:"nonce"`
	Deleted          bool            `json:"deleted"`
	ExpectedRevision int64           `json:"expected_revision"`
}

type pushResponse struct {
	Items          []domain.VaultItem `json:"items"`
	LatestRevision int64              `json:"latest_revision"`
	Conflicts      []string           `json:"conflicts,omitempty"`
}

func (s *Server) handlePush(w http.ResponseWriter, r *http.Request) {
	userID, _ := mw.UserIDFromContext(r.Context())
	var req pushRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	var applied []domain.VaultItem
	var conflicts []string
	for _, pi := range req.Items {
		if pi.ID == "" || !pi.Type.Valid() {
			writeError(w, http.StatusBadRequest, "invalid item")
			return
		}
		if pi.Deleted {
			it, err := s.items.SoftDelete(r.Context(), userID, pi.ID, pi.ExpectedRevision)
			if errors.Is(err, domain.ErrConflict) {
				conflicts = append(conflicts, pi.ID)
				continue
			}
			if errors.Is(err, domain.ErrNotFound) {
				// Создаём tombstone через upsert.
				item := &domain.VaultItem{
					ID:      pi.ID,
					Type:    pi.Type,
					Payload: pi.Payload,
					Nonce:   pi.Nonce,
					Deleted: true,
				}
				if err := s.items.Upsert(r.Context(), userID, item, -1); err != nil {
					writeError(w, http.StatusInternalServerError, "delete failed")
					return
				}
				applied = append(applied, *item)
				continue
			}
			if err != nil {
				writeError(w, http.StatusInternalServerError, "delete failed")
				return
			}
			applied = append(applied, *it)
			continue
		}
		item := &domain.VaultItem{
			ID:      pi.ID,
			Type:    pi.Type,
			Payload: pi.Payload,
			Nonce:   pi.Nonce,
			Deleted: false,
		}
		err := s.items.Upsert(r.Context(), userID, item, pi.ExpectedRevision)
		if errors.Is(err, domain.ErrConflict) {
			conflicts = append(conflicts, pi.ID)
			continue
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "upsert failed")
			return
		}
		applied = append(applied, *item)
	}
	latest, err := s.items.MaxRevision(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "revision failed")
		return
	}
	writeJSON(w, http.StatusOK, pushResponse{Items: applied, LatestRevision: latest, Conflicts: conflicts})
}

func (s *Server) handleGetItem(w http.ResponseWriter, r *http.Request) {
	userID, _ := mw.UserIDFromContext(r.Context())
	id := r.PathValue("id")
	it, err := s.items.GetItem(r.Context(), userID, id)
	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "get failed")
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	userID, _ := mw.UserIDFromContext(r.Context())
	var item domain.VaultItem
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if !item.Type.Valid() || len(item.Payload) == 0 || len(item.Nonce) == 0 {
		writeError(w, http.StatusBadRequest, "invalid item")
		return
	}
	if err := s.items.Upsert(r.Context(), userID, &item, 0); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			writeError(w, http.StatusConflict, "item exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "create failed")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleUpdateItem(w http.ResponseWriter, r *http.Request) {
	userID, _ := mw.UserIDFromContext(r.Context())
	id := r.PathValue("id")
	var body struct {
		Type             domain.ItemType `json:"type"`
		Payload          []byte          `json:"payload"`
		Nonce            []byte          `json:"nonce"`
		ExpectedRevision int64           `json:"expected_revision"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	item := &domain.VaultItem{ID: id, Type: body.Type, Payload: body.Payload, Nonce: body.Nonce}
	if !item.Type.Valid() {
		writeError(w, http.StatusBadRequest, "invalid type")
		return
	}
	if err := s.items.Upsert(r.Context(), userID, item, body.ExpectedRevision); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			writeError(w, http.StatusConflict, "revision conflict")
			return
		}
		writeError(w, http.StatusInternalServerError, "update failed")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	userID, _ := mw.UserIDFromContext(r.Context())
	id := r.PathValue("id")
	var expected int64 = -1
	if v := r.URL.Query().Get("expected_revision"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid expected_revision")
			return
		}
		expected = n
	}
	it, err := s.items.SoftDelete(r.Context(), userID, id, expected)
	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if errors.Is(err, domain.ErrConflict) {
		writeError(w, http.StatusConflict, "revision conflict")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "delete failed")
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
