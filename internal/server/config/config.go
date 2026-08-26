// Package config загружает конфигурацию сервера из переменных окружения.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config содержит настройки сервера во время выполнения.
type Config struct {
	// Addr — адрес HTTP-слушателя, например ":8080".
	Addr string
	// DatabaseURL — DSN PostgreSQL. Пустое значение включает in-memory хранилище.
	DatabaseURL string
	// JWTSecret — секрет подписи токенов сессии.
	JWTSecret string
	// TokenTTL — время жизни JWT.
	TokenTTL time.Duration
}

// Load читает конфигурацию из окружения.
func Load() (Config, error) {
	cfg := Config{
		Addr:        getenv("GOPHKEEPER_ADDR", ":8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   getenv("JWT_SECRET", "dev-secret-change-me"),
		TokenTTL:    24 * time.Hour,
	}
	if v := os.Getenv("TOKEN_TTL_HOURS"); v != "" {
		h, err := strconv.Atoi(v)
		if err != nil {
			return cfg, fmt.Errorf("TOKEN_TTL_HOURS: %w", err)
		}
		cfg.TokenTTL = time.Duration(h) * time.Hour
	}
	return cfg, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
