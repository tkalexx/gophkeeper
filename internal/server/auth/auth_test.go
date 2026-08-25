package auth_test

import (
	"testing"
	"time"

	"github.com/tkalexx/gophkeeper/internal/server/auth"
)

func TestHashAndCheckPassword(t *testing.T) {
	s := auth.NewService("secret", time.Hour)
	hash, err := s.HashPassword("password123")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CheckPassword(hash, "password123"); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckPassword(hash, "wrong"); err == nil {
		t.Fatal("expected error")
	}
}

func TestIssueAndParseToken(t *testing.T) {
	s := auth.NewService("secret", time.Hour)
	token, err := s.IssueToken("uid-1", "alice")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := s.ParseToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != "uid-1" || claims.Login != "alice" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestParseTokenRejectsGarbage(t *testing.T) {
	s := auth.NewService("secret", time.Hour)
	if _, err := s.ParseToken("not.a.token"); err == nil {
		t.Fatal("expected error")
	}
}
