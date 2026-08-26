// Package config определяет пути клиента и значения по умолчанию.
package config

import (
	"os"
	"path/filepath"
)

// Paths хранит расположения файлов, используемые CLI.
type Paths struct {
	// ConfigDir — ~/.gophkeeper (или GOPHKEEPER_HOME).
	ConfigDir string
	// DBPath — путь к SQLite vault.
	DBPath string
}

// DefaultPaths возвращает стандартные пути клиента.
func DefaultPaths() (Paths, error) {
	home := os.Getenv("GOPHKEEPER_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, err
		}
		home = filepath.Join(userHome, ".gophkeeper")
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return Paths{}, err
	}
	return Paths{
		ConfigDir: home,
		DBPath:    filepath.Join(home, "vault.db"),
	}, nil
}

// DefaultServerURL используется, если --server не задан.
func DefaultServerURL() string {
	if v := os.Getenv("GOPHKEEPER_SERVER"); v != "" {
		return v
	}
	return "http://localhost:8080"
}
