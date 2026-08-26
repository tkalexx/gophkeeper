package crypto_test

import (
	"bytes"
	"testing"

	"github.com/tkalexx/gophkeeper/internal/crypto"
	"github.com/tkalexx/gophkeeper/internal/domain"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	salt, err := crypto.NewSalt()
	if err != nil {
		t.Fatal(err)
	}
	key := crypto.DeriveKey("correct horse battery staple", salt)
	in := domain.LoginPayload{Name: "gh", Login: "u", Password: "p", Meta: "m"}
	ct, nonce, err := crypto.Encrypt(key, in)
	if err != nil {
		t.Fatal(err)
	}
	var out domain.LoginPayload
	if err := crypto.Decrypt(key, ct, nonce, &out); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("got %+v want %+v", out, in)
	}
}

func TestDecryptWrongKey(t *testing.T) {
	salt, _ := crypto.NewSalt()
	key := crypto.DeriveKey("a", salt)
	ct, nonce, err := crypto.Encrypt(key, "secret")
	if err != nil {
		t.Fatal(err)
	}
	bad := crypto.DeriveKey("b", salt)
	var out string
	if err := crypto.Decrypt(bad, ct, nonce, &out); err != crypto.ErrInvalidCiphertext {
		t.Fatalf("got %v want ErrInvalidCiphertext", err)
	}
}

func TestDeriveKeyDeterministic(t *testing.T) {
	salt := bytes.Repeat([]byte{1}, crypto.SaltSize)
	a := crypto.DeriveKey("pw", salt)
	b := crypto.DeriveKey("pw", salt)
	if !bytes.Equal(a, b) {
		t.Fatal("keys differ")
	}
	c := crypto.DeriveKey("other", salt)
	if bytes.Equal(a, c) {
		t.Fatal("different passwords produced same key")
	}
}
