//go:build !postgres

package main

import (
	"fmt"
	"log"

	"github.com/tkalexx/gophkeeper/internal/server/config"
	"github.com/tkalexx/gophkeeper/internal/server/store"
)

func openStore(cfg config.Config) (store.UserRepository, store.ItemRepository, func(), error) {
	if cfg.DatabaseURL != "" {
		return nil, nil, nil, fmt.Errorf("DATABASE_URL is set, but this binary was built without postgres support; rebuild with: go build -tags postgres ./cmd/server")
	}
	log.Println("using in-memory store")
	mem := store.NewMemory()
	return mem, mem, nil, nil
}
