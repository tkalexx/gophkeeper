package api_test

import (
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

	c := api.New(ts.URL + "/")
	token, err := c.Register("u1", "password1")
	if err != nil || token == "" {
		t.Fatalf("%v %q", err, token)
	}
	token2, err := c.Login("u1", "password1")
	if err != nil || token2 == "" {
		t.Fatalf("%v", err)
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
	if _, err := c.Register("u", "short"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := c.Login("nope", "password1"); err == nil {
		t.Fatal("expected error")
	}
	c2 := api.New(ts.URL)
	if _, err := c2.Pull(0); err == nil {
		t.Fatal("expected unauthorized")
	}
	// health via raw client to keep server warm
	res, _ := http.Get(ts.URL + "/healthz")
	if res != nil {
		res.Body.Close()
	}
}
