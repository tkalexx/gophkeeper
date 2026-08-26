package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tkalexx/gophkeeper/internal/domain"
	"github.com/tkalexx/gophkeeper/internal/server/api"
	"github.com/tkalexx/gophkeeper/internal/server/auth"
	"github.com/tkalexx/gophkeeper/internal/server/store"
)

func setup(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	mem := store.NewMemory()
	authSvc := auth.NewService("test-secret", time.Hour)
	ts := httptest.NewServer(api.New(authSvc, mem, mem).Router())
	t.Cleanup(ts.Close)

	body, _ := json.Marshal(map[string]any{
		"login": "bob", "password": "password1",
		"salt": []byte("0123456789abcdef"),
	})
	res, err := http.Post(ts.URL+"/api/v1/register", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("register %d", res.StatusCode)
	}
	var tok struct {
		Token string `json:"token"`
		Salt  []byte `json:"salt"`
	}
	_ = json.NewDecoder(res.Body).Decode(&tok)
	if len(tok.Salt) != 16 {
		t.Fatalf("expected salt in register response")
	}
	return ts, tok.Token
}

func TestRegisterLoginSync(t *testing.T) {
	ts, token := setup(t)

	loginRes, err := http.Post(ts.URL+"/api/v1/login", "application/json", bytes.NewBufferString(`{"login":"bob","password":"password1"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer loginRes.Body.Close()
	if loginRes.StatusCode != http.StatusOK {
		t.Fatalf("login status %d", loginRes.StatusCode)
	}

	item := map[string]any{
		"items": []map[string]any{{
			"id":                "11111111-1111-1111-1111-111111111111",
			"type":              domain.TypeText,
			"payload":           []byte("cipher"),
			"nonce":             []byte("123456789012"),
			"deleted":           false,
			"expected_revision": 0,
		}},
	}
	body, _ := json.Marshal(item)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/sync", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	pushRes, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer pushRes.Body.Close()
	if pushRes.StatusCode != http.StatusOK {
		t.Fatalf("push status %d", pushRes.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/sync?since=0", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	pullRes, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer pullRes.Body.Close()
	var pull struct {
		Items          []domain.VaultItem `json:"items"`
		LatestRevision int64              `json:"latest_revision"`
	}
	_ = json.NewDecoder(pullRes.Body).Decode(&pull)
	if len(pull.Items) != 1 || pull.LatestRevision < 1 {
		t.Fatalf("pull %+v", pull)
	}
}

func TestItemCRUD(t *testing.T) {
	ts, token := setup(t)
	createBody := map[string]any{
		"id":      "22222222-2222-2222-2222-222222222222",
		"type":    domain.TypeLogin,
		"payload": []byte("ct"),
		"nonce":   []byte("nonce1234567"),
	}
	b, _ := json.Marshal(createBody)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/items", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create %d", res.StatusCode)
	}
	var created domain.VaultItem
	_ = json.NewDecoder(res.Body).Decode(&created)
	if created.Revision < 1 {
		t.Fatalf("%+v", created)
	}

	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/items/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	getRes, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer getRes.Body.Close()
	if getRes.StatusCode != http.StatusOK {
		t.Fatalf("get %d", getRes.StatusCode)
	}

	upd := map[string]any{
		"type":              domain.TypeLogin,
		"payload":           []byte("ct2"),
		"nonce":             []byte("nonce1234567"),
		"expected_revision": created.Revision,
	}
	ub, _ := json.Marshal(upd)
	req, _ = http.NewRequest(http.MethodPut, ts.URL+"/api/v1/items/"+created.ID, bytes.NewReader(ub))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	updRes, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer updRes.Body.Close()
	if updRes.StatusCode != http.StatusOK {
		t.Fatalf("update %d", updRes.StatusCode)
	}
	var updated domain.VaultItem
	_ = json.NewDecoder(updRes.Body).Decode(&updated)

	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/v1/items/%s?expected_revision=%d", ts.URL, created.ID, updated.Revision), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	delRes, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer delRes.Body.Close()
	if delRes.StatusCode != http.StatusOK {
		t.Fatalf("delete %d", delRes.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/items/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	missing, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 got %d", missing.StatusCode)
	}
}

func TestRegisterValidationAndConflict(t *testing.T) {
	mem := store.NewMemory()
	ts := httptest.NewServer(api.New(auth.NewService("s", time.Hour), mem, mem).Router())
	defer ts.Close()

	res, err := http.Post(ts.URL+"/api/v1/register", "application/json", bytes.NewBufferString(`{"login":"a","password":"short"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", res.StatusCode)
	}

	res, err = http.Post(ts.URL+"/api/v1/register", "application/json", bytes.NewBufferString(`{"login":"carol","password":"password1"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing salt status %d", res.StatusCode)
	}

	body, _ := json.Marshal(map[string]any{
		"login": "carol", "password": "password1",
		"salt": []byte("0123456789abcdef"),
	})
	res, err = http.Post(ts.URL+"/api/v1/register", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("first register status %d", res.StatusCode)
	}
	res, err = http.Post(ts.URL+"/api/v1/register", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestUnauthorized(t *testing.T) {
	mem := store.NewMemory()
	srv := api.New(auth.NewService("s", time.Hour), mem, mem)
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	res, err := http.Get(ts.URL + "/api/v1/sync")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestHealthz(t *testing.T) {
	mem := store.NewMemory()
	ts := httptest.NewServer(api.New(auth.NewService("s", time.Hour), mem, mem).Router())
	defer ts.Close()
	res, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%d", res.StatusCode)
	}
}

func TestPushDeleteTombstone(t *testing.T) {
	ts, token := setup(t)
	id := "33333333-3333-3333-3333-333333333333"
	payload := map[string]any{
		"items": []map[string]any{{
			"id": id, "type": domain.TypeText, "payload": []byte("a"), "nonce": []byte("123456789012"),
			"deleted": false, "expected_revision": 0,
		}},
	}
	b, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/sync", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, _ := http.DefaultClient.Do(req)
	res.Body.Close()

	delPayload := map[string]any{
		"items": []map[string]any{{
			"id": id, "type": domain.TypeText, "payload": []byte("a"), "nonce": []byte("123456789012"),
			"deleted": true, "expected_revision": 1,
		}},
	}
	b, _ = json.Marshal(delPayload)
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/sync", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%d", res.StatusCode)
	}
}

func TestBadLogin(t *testing.T) {
	ts, _ := setup(t)
	res, err := http.Post(ts.URL+"/api/v1/login", "application/json", bytes.NewBufferString(`{"login":"bob","password":"wrongpass"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("%d", res.StatusCode)
	}
}
