package sync_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/tkalexx/gophkeeper/internal/client/api"
	"github.com/tkalexx/gophkeeper/internal/client/local"
	"github.com/tkalexx/gophkeeper/internal/client/sync"
	"github.com/tkalexx/gophkeeper/internal/domain"
	srvapi "github.com/tkalexx/gophkeeper/internal/server/api"
	"github.com/tkalexx/gophkeeper/internal/server/auth"
	"github.com/tkalexx/gophkeeper/internal/server/store"
)

func TestSyncPushPull(t *testing.T) {
	mem := store.NewMemory()
	authSvc := auth.NewService("secret", time.Hour)
	ts := httptest.NewServer(srvapi.New(authSvc, mem, mem).Router())
	defer ts.Close()

	client := api.New(ts.URL)
	token, err := client.Register("syncuser", "password1")
	if err != nil {
		t.Fatal(err)
	}

	st, err := local.New(filepath.Join(t.TempDir(), "v.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SaveSession(local.Session{
		ServerURL:      ts.URL,
		Login:          "syncuser",
		Token:          token,
		Salt:           []byte("0123456789abcdef"),
		MasterKeyCheck: []byte("x"),
		MasterKeyNonce: []byte("y"),
	}); err != nil {
		t.Fatal(err)
	}

	it := local.LocalItem{
		VaultItem: domain.VaultItem{
			ID:        "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
			Type:      domain.TypeText,
			Payload:   []byte("cipher"),
			Nonce:     []byte("nonce-12byte"),
			UpdatedAt: time.Now().UTC(),
		},
		Dirty:            true,
		ExpectedRevision: 0,
	}
	if err := st.UpsertLocal(it); err != nil {
		t.Fatal(err)
	}

	res, err := sync.New(st, client).Run()
	if err != nil {
		t.Fatal(err)
	}
	if res.Pushed != 1 || res.Revision < 1 {
		b, _ := json.Marshal(res)
		t.Fatalf("unexpected result %s", b)
	}
	dirty, err := st.DirtyItems()
	if err != nil || len(dirty) != 0 {
		t.Fatalf("dirty left: %v %d", err, len(dirty))
	}

	// Second device pulls
	st2, err := local.New(filepath.Join(t.TempDir(), "v2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	if err := st2.SaveSession(local.Session{
		ServerURL:      ts.URL,
		Login:          "syncuser",
		Token:          token,
		Salt:           []byte("0123456789abcdef"),
		MasterKeyCheck: []byte("x"),
		MasterKeyNonce: []byte("y"),
	}); err != nil {
		t.Fatal(err)
	}
	res2, err := sync.New(st2, client).Run()
	if err != nil {
		t.Fatal(err)
	}
	if res2.Pulled != 1 {
		t.Fatalf("pulled=%d", res2.Pulled)
	}
	list, err := st2.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("list %v %d", err, len(list))
	}
}

func TestClientRegisterUnauthorizedSync(t *testing.T) {
	mem := store.NewMemory()
	ts := httptest.NewServer(srvapi.New(auth.NewService("s", time.Hour), mem, mem).Router())
	defer ts.Close()
	c := api.New(ts.URL)
	if _, err := c.Pull(0); err == nil {
		t.Fatal("expected unauthorized")
	}
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/healthz", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
}
