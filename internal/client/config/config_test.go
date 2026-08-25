package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tkalexx/gophkeeper/internal/client/config"
)

func TestDefaultPaths(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOPHKEEPER_HOME", dir)
	p, err := config.DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	if p.ConfigDir != dir || p.DBPath != filepath.Join(dir, "vault.db") {
		t.Fatalf("%+v", p)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultServerURL(t *testing.T) {
	t.Setenv("GOPHKEEPER_SERVER", "")
	if config.DefaultServerURL() != "http://localhost:8080" {
		t.Fatal(config.DefaultServerURL())
	}
	t.Setenv("GOPHKEEPER_SERVER", "http://example")
	if config.DefaultServerURL() != "http://example" {
		t.Fatal(config.DefaultServerURL())
	}
}
