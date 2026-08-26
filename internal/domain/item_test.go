package domain_test

import (
	"testing"

	"github.com/tkalexx/gophkeeper/internal/domain"
)

func TestItemTypeValid(t *testing.T) {
	cases := map[domain.ItemType]bool{
		domain.TypeLogin:     true,
		domain.TypeText:      true,
		domain.TypeBinary:    true,
		domain.TypeCard:      true,
		domain.TypeOTP:       true,
		domain.ItemType("x"): false,
	}
	for typ, want := range cases {
		if got := typ.Valid(); got != want {
			t.Fatalf("%s: got %v want %v", typ, got, want)
		}
	}
}
