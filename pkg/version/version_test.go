package version_test

import (
	"strings"
	"testing"

	"github.com/tkalexx/gophkeeper/pkg/version"
)

func TestInfo(t *testing.T) {
	s := version.Info()
	if !strings.Contains(s, "gophkeeper") {
		t.Fatalf("%q", s)
	}
}
