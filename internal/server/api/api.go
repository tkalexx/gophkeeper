// Package api реализует HTTP REST API GophKeeper.
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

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

// Router возвращает настроенный роутер chi.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/register", s.handleRegister)
		r.Post("/login", s.handleLogin)

		r.Group(func(r chi.Router) {
			r.Use(mw.Auth(s.auth))
			r.Get("/sync", s.handlePull)
			r.Post("/sync", s.handlePush)
			r.Get("/items/{id}", s.handleGetItem)
			r.Post("/items", s.handleCreateItem)
			r.Put("/items/{id}", s.handleUpdateItem)
			r.Delete("/items/{id}", s.handleDeleteItem)
		})
	})
	return r
}

type credentialsRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

type tokenResponse struct {
	Token string `json:"token"`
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
	hash, err := s.auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "hash failed")
		return
	}
	user := &domain.User{
		ID:           uuid.NewString(),
		Login:        req.Login,
		PasswordHash: hash,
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
	writeJSON(w, http.StatusCreated, tokenResponse{Token: token})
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
	writeJSON(w, http.StatusOK, tokenResponse{Token: token})
}

type pullResponse struct {
	Items          []domain.VaultItem `json:"items"`
	LatestRevision int64              `json:"latest_revision"`
}

func (s *Server) handlePull(w http.ResponseWriter, r *http.Request) {
	userID, _ := mw.UserIDFromContext(r.Context())
	var since int64
	if v := r.URL.Query().Get("since"); v != "" {
		if _, err := parseInt64(v, &since); err != nil {
			writeError(w, http.StatusBadRequest, "invalid since")
			return
		}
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
	id := chi.URLParam(r, "id")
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
	id := chi.URLParam(r, "id")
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
	id := chi.URLParam(r, "id")
	var expected int64 = -1
	if v := r.URL.Query().Get("expected_revision"); v != "" {
		if _, err := parseInt64(v, &expected); err != nil {
			writeError(w, http.StatusBadRequest, "invalid expected_revision")
			return
		}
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

func parseInt64(s string, dest *int64) (int, error) {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("not an int")
		}
		n = n*10 + int64(c-'0')
	}
	*dest = n
	return 0, nil
}
