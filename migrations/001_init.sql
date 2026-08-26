-- Applied automatically by the server on startup (see store.Postgres.Migrate).
-- Kept here for documentation / manual ops.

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

-- Для уже существующих БД без колонки salt.
ALTER TABLE users ADD COLUMN IF NOT EXISTS salt BYTEA;
