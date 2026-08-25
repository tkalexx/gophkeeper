//go:build postgres

package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tkalexx/gophkeeper/internal/server/config"
	"github.com/tkalexx/gophkeeper/internal/server/store"
	"github.com/tkalexx/gophkeeper/internal/server/store/pg"
)

func openStore(cfg config.Config) (store.UserRepository, store.ItemRepository, func(), error) {
	if cfg.DatabaseURL == "" {
		log.Println("DATABASE_URL not set; using in-memory store")
		mem := store.NewMemory()
		return mem, mem, nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("postgres: %w", err)
	}
	pgStore := pg.NewPostgres(pool)
	if err := pgStore.Migrate(ctx); err != nil {
		pool.Close()
		return nil, nil, nil, fmt.Errorf("migrate: %w", err)
	}
	log.Println("using PostgreSQL store")
	return pgStore, pgStore, pool.Close, nil
}
