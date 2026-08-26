//go:build postgres

// Package pg реализует персистентность GophKeeper на PostgreSQL.
package pg

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tkalexx/gophkeeper/internal/domain"
)

// Postgres реализует UserRepository и ItemRepository через PostgreSQL.
type Postgres struct {
	pool *pgxpool.Pool
}

// NewPostgres оборачивает существующий пул соединений.
func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

// Migrate применяет схему, необходимую серверу.
func (p *Postgres) Migrate(ctx context.Context) error {
	const q = `
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY,
    login TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    salt BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS vault_items (
    id UUID NOT NULL,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type TEXT NOT NULL,
    payload BYTEA NOT NULL,
    nonce BYTEA NOT NULL,
    revision BIGINT NOT NULL,
    deleted BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, id)
);

CREATE INDEX IF NOT EXISTS vault_items_user_rev_idx ON vault_items(user_id, revision);

CREATE TABLE IF NOT EXISTS user_revisions (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    revision BIGINT NOT NULL DEFAULT 0
);

ALTER TABLE users ADD COLUMN IF NOT EXISTS salt BYTEA;
`
	_, err := p.pool.Exec(ctx, q)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

// Create реализует UserRepository.
func (p *Postgres) Create(ctx context.Context, user *domain.User) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx,
		`INSERT INTO users (id, login, password_hash, salt, created_at) VALUES ($1, $2, $3, $4, $5)`,
		user.ID, user.Login, user.PasswordHash, user.Salt, user.CreatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return domain.ErrAlreadyExists
		}
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO user_revisions (user_id, revision) VALUES ($1, 0)`, user.ID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ByLogin реализует UserRepository.
func (p *Postgres) ByLogin(ctx context.Context, login string) (*domain.User, error) {
	var u domain.User
	err := p.pool.QueryRow(ctx,
		`SELECT id, login, password_hash, salt, created_at FROM users WHERE login = $1`, login,
	).Scan(&u.ID, &u.Login, &u.PasswordHash, &u.Salt, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// GetUser реализует UserRepository.
func (p *Postgres) GetUser(ctx context.Context, id string) (*domain.User, error) {
	var u domain.User
	err := p.pool.QueryRow(ctx,
		`SELECT id, login, password_hash, salt, created_at FROM users WHERE id = $1`, id,
	).Scan(&u.ID, &u.Login, &u.PasswordHash, &u.Salt, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (p *Postgres) bumpRevision(ctx context.Context, tx pgx.Tx, userID string) (int64, error) {
	var rev int64
	err := tx.QueryRow(ctx,
		`UPDATE user_revisions SET revision = revision + 1 WHERE user_id = $1 RETURNING revision`,
		userID,
	).Scan(&rev)
	return rev, err
}

// Upsert реализует ItemRepository.
func (p *Postgres) Upsert(ctx context.Context, userID string, item *domain.VaultItem, expectedRevision int64) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var curRev int64
	var deleted bool
	err = tx.QueryRow(ctx,
		`SELECT revision, deleted FROM vault_items WHERE user_id = $1 AND id = $2 FOR UPDATE`,
		userID, item.ID,
	).Scan(&curRev, &deleted)
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if exists {
		if expectedRevision >= 0 && curRev != expectedRevision {
			return domain.ErrConflict
		}
	} else if expectedRevision > 0 {
		return domain.ErrConflict
	}

	rev, err := p.bumpRevision(ctx, tx, userID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	_, err = tx.Exec(ctx, `
INSERT INTO vault_items (id, user_id, type, payload, nonce, revision, deleted, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
ON CONFLICT (user_id, id) DO UPDATE SET
  type = EXCLUDED.type,
  payload = EXCLUDED.payload,
  nonce = EXCLUDED.nonce,
  revision = EXCLUDED.revision,
  deleted = EXCLUDED.deleted,
  updated_at = EXCLUDED.updated_at
`, item.ID, userID, string(item.Type), item.Payload, item.Nonce, rev, item.Deleted, now)
	if err != nil {
		return err
	}
	item.UserID = userID
	item.Revision = rev
	item.UpdatedAt = now
	return tx.Commit(ctx)
}

// GetItem реализует ItemRepository.
func (p *Postgres) GetItem(ctx context.Context, userID, id string) (*domain.VaultItem, error) {
	var it domain.VaultItem
	var typ string
	err := p.pool.QueryRow(ctx, `
SELECT id, user_id, type, payload, nonce, revision, deleted, updated_at
FROM vault_items WHERE user_id = $1 AND id = $2 AND deleted = FALSE
`, userID, id).Scan(&it.ID, &it.UserID, &typ, &it.Payload, &it.Nonce, &it.Revision, &it.Deleted, &it.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	it.Type = domain.ItemType(typ)
	return &it, nil
}

// ListSince реализует ItemRepository.
func (p *Postgres) ListSince(ctx context.Context, userID string, since int64) ([]domain.VaultItem, error) {
	rows, err := p.pool.Query(ctx, `
SELECT id, user_id, type, payload, nonce, revision, deleted, updated_at
FROM vault_items WHERE user_id = $1 AND revision > $2 ORDER BY revision
`, userID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.VaultItem
	for rows.Next() {
		var it domain.VaultItem
		var typ string
		if err := rows.Scan(&it.ID, &it.UserID, &typ, &it.Payload, &it.Nonce, &it.Revision, &it.Deleted, &it.UpdatedAt); err != nil {
			return nil, err
		}
		it.Type = domain.ItemType(typ)
		out = append(out, it)
	}
	return out, rows.Err()
}

// SoftDelete реализует ItemRepository.
func (p *Postgres) SoftDelete(ctx context.Context, userID, id string, expectedRevision int64) (*domain.VaultItem, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var it domain.VaultItem
	var typ string
	err = tx.QueryRow(ctx, `
SELECT id, user_id, type, payload, nonce, revision, deleted, updated_at
FROM vault_items WHERE user_id = $1 AND id = $2 FOR UPDATE
`, userID, id).Scan(&it.ID, &it.UserID, &typ, &it.Payload, &it.Nonce, &it.Revision, &it.Deleted, &it.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if it.Deleted {
		return nil, domain.ErrNotFound
	}
	it.Type = domain.ItemType(typ)
	if expectedRevision >= 0 && it.Revision != expectedRevision {
		return nil, domain.ErrConflict
	}
	rev, err := p.bumpRevision(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	_, err = tx.Exec(ctx,
		`UPDATE vault_items SET deleted = TRUE, revision = $1, updated_at = $2 WHERE user_id = $3 AND id = $4`,
		rev, now, userID, id,
	)
	if err != nil {
		return nil, err
	}
	it.Deleted = true
	it.Revision = rev
	it.UpdatedAt = now
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &it, nil
}

// MaxRevision реализует ItemRepository.
func (p *Postgres) MaxRevision(ctx context.Context, userID string) (int64, error) {
	var rev int64
	err := p.pool.QueryRow(ctx, `SELECT revision FROM user_revisions WHERE user_id = $1`, userID).Scan(&rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return rev, err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
