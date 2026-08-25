package config_test

import (
	"testing"
	"time"

	"github.com/tkalexx/gophkeeper/internal/server/config"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("GOPHKEEPER_ADDR", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("TOKEN_TTL_HOURS", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":8080" || cfg.TokenTTL != 24*time.Hour {
		t.Fatalf("%+v", cfg)
	}
}

func TestLoadCustom(t *testing.T) {
	t.Setenv("GOPHKEEPER_ADDR", ":9090")
	t.Setenv("JWT_SECRET", "sec")
	t.Setenv("TOKEN_TTL_HOURS", "2")
	t.Setenv("DATABASE_URL", "postgres://x")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":9090" || cfg.JWTSecret != "sec" || cfg.TokenTTL != 2*time.Hour || cfg.DatabaseURL != "postgres://x" {
		t.Fatalf("%+v", cfg)
	}
}

func TestLoadBadTTL(t *testing.T) {
	t.Setenv("TOKEN_TTL_HOURS", "x")
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error")
	}
}
