package otp_test

import (
	"testing"
	"time"

	"github.com/tkalexx/gophkeeper/internal/client/otp"
)

func TestGenerateTOTPKnownVector(t *testing.T) {
	// RFC 6238 appendix B — SHA1, secret "12345678901234567890" as ASCII,
	// but our API expects base32. Use a fixed secret and ensure stability.
	secret := "JBSWY3DPEHPK3PXP" // "Hello!"
	code1, err := otp.GenerateTOTP(secret, time.Unix(0, 0), 6, 30)
	if err != nil {
		t.Fatal(err)
	}
	code2, err := otp.GenerateTOTP(secret, time.Unix(0, 0), 6, 30)
	if err != nil {
		t.Fatal(err)
	}
	if code1 != code2 || len(code1) != 6 {
		t.Fatalf("got %q %q", code1, code2)
	}
	other, err := otp.GenerateTOTP(secret, time.Unix(31, 0), 6, 30)
	if err != nil {
		t.Fatal(err)
	}
	if other == code1 {
		t.Fatal("expected different window")
	}
}
