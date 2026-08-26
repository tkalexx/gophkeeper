package api_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tkalexx/gophkeeper/internal/client/api"
	"github.com/tkalexx/gophkeeper/internal/domain"
	srvapi "github.com/tkalexx/gophkeeper/internal/server/api"
	"github.com/tkalexx/gophkeeper/internal/server/auth"
	"github.com/tkalexx/gophkeeper/internal/server/store"
)

func TestClientRegisterLoginPushPull(t *testing.T) {
	mem := store.NewMemory()
	ts := httptest.NewServer(srvapi.New(auth.NewService("s", time.Hour), mem, mem).Router())
	defer ts.Close()

	salt := []byte("0123456789abcdef")
	c := api.New(ts.URL + "/")
	reg, err := c.Register("u1", "password1", salt)
	if err != nil || reg.Token == "" {
		t.Fatalf("%v %+v", err, reg)
	}
	if !bytes.Equal(reg.Salt, salt) {
		t.Fatalf("salt mismatch")
	}
	login, err := c.Login("u1", "password1")
	if err != nil || login.Token == "" {
		t.Fatalf("%v", err)
	}
	if !bytes.Equal(login.Salt, salt) {
		t.Fatalf("login salt mismatch")
	}
	push, err := c.Push([]api.PushItem{{
		ID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", Type: domain.TypeText,
		Payload: []byte("p"), Nonce: []byte("123456789012"), ExpectedRevision: 0,
	}})
	if err != nil || len(push.Items) != 1 {
		t.Fatalf("%v %+v", err, push)
	}
	pull, err := c.Pull(0)
	if err != nil || len(pull.Items) != 1 {
		t.Fatalf("%v %+v", err, pull)
	}
}

func TestClientErrors(t *testing.T) {
	mem := store.NewMemory()
	ts := httptest.NewServer(srvapi.New(auth.NewService("s", time.Hour), mem, mem).Router())
	defer ts.Close()
	c := api.New(ts.URL)
	if _, err := c.Register("u", "short", []byte("0123456789abcdef")); err == nil {
		t.Fatal("expected error")
	}
	if _, err := c.Login("nope", "password1"); err == nil {
		t.Fatal("expected error")
	}
	c2 := api.New(ts.URL)
	if _, err := c2.Pull(0); err == nil {
		t.Fatal("expected unauthorized")
	}
	res, _ := http.Get(ts.URL + "/healthz")
	if res != nil {
		res.Body.Close()
	}
}
