package vault_test

import (
	"testing"

	"github.com/tkalexx/gophkeeper/internal/client/local"
	"github.com/tkalexx/gophkeeper/internal/client/vault"
	"github.com/tkalexx/gophkeeper/internal/domain"
)

func TestSessionCryptoAndEncrypt(t *testing.T) {
	salt, check, nonce, key, err := vault.NewSessionCrypto("master-password")
	if err != nil {
		t.Fatal(err)
	}
	sess := &local.Session{Salt: salt, MasterKeyCheck: check, MasterKeyNonce: nonce}
	got, err := vault.Unlock(sess, "master-password")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(key) {
		t.Fatal("key mismatch")
	}
	if _, err := vault.Unlock(sess, "wrong"); err == nil {
		t.Fatal("expected error")
	}

	it, err := vault.EncryptLogin(key, domain.LoginPayload{Name: "n", Login: "l", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	name, err := vault.NameOf(key, it)
	if err != nil || name != "n" {
		t.Fatalf("%v %q", err, name)
	}
}

func TestEncryptAllTypes(t *testing.T) {
	_, _, _, key, err := vault.NewSessionCrypto("pw")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		mk   func() (*local.LocalItem, error)
		want string
	}{
		{"text", func() (*local.LocalItem, error) {
			return vault.EncryptText(key, domain.TextPayload{Name: "t", Text: "x"})
		}, "t"},
		{"binary", func() (*local.LocalItem, error) {
			return vault.EncryptBinary(key, domain.BinaryPayload{Name: "b", Data: []byte{1}})
		}, "b"},
		{"card", func() (*local.LocalItem, error) {
			return vault.EncryptCard(key, domain.CardPayload{Name: "c", Number: "4111", Holder: "H", Expiry: "01/30", CVV: "123"})
		}, "c"},
		{"otp", func() (*local.LocalItem, error) {
			return vault.EncryptOTP(key, domain.OTPPayload{Name: "o", Secret: "JBSWY3DPEHPK3PXP"})
		}, "o"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it, err := tc.mk()
			if err != nil {
				t.Fatal(err)
			}
			n, err := vault.NameOf(key, it)
			if err != nil || n != tc.want {
				t.Fatalf("%v %q", err, n)
			}
			var sink any
			switch it.Type {
			case domain.TypeText:
				var p domain.TextPayload
				sink = &p
			case domain.TypeBinary:
				var p domain.BinaryPayload
				sink = &p
			case domain.TypeCard:
				var p domain.CardPayload
				sink = &p
			case domain.TypeOTP:
				var p domain.OTPPayload
				sink = &p
			}
			if err := vault.DecryptInto(key, it, sink); err != nil {
				t.Fatal(err)
			}
		})
	}
}
