// Package local предоставляет локальное SQLite-хранилище vault и сессии клиента.
package local

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/tkalexx/gophkeeper/internal/domain"

	_ "modernc.org/sqlite"
)

// Store — локальная SQLite-база для записей vault и метаданных сессии.
type Store struct {
	db *sql.DB
}

// Session хранит персистентные поля клиентской сессии.
type Session struct {
	ServerURL      string
	Login          string
	Token          string
	Salt           []byte
	LastRevision   int64
	MasterKeyCheck []byte // зашифрованный известный plaintext для проверки мастер-пароля
	MasterKeyNonce []byte
}

// New открывает (или создаёт) SQLite-базу по path и применяет схему.
func New(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close закрывает базу данных.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	const q = `
CREATE TABLE IF NOT EXISTS session (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    server_url TEXT NOT NULL,
    login TEXT NOT NULL,
    token TEXT NOT NULL,
    salt BLOB NOT NULL,
    last_revision INTEGER NOT NULL DEFAULT 0,
    master_key_check BLOB NOT NULL,
    master_key_nonce BLOB NOT NULL
);

CREATE TABLE IF NOT EXISTS items (
    id TEXT PRIMARY KEY,
    type TEXT NOT NULL,
    payload BLOB NOT NULL,
    nonce BLOB NOT NULL,
    revision INTEGER NOT NULL DEFAULT 0,
    deleted INTEGER NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL,
    dirty INTEGER NOT NULL DEFAULT 0,
    expected_revision INTEGER NOT NULL DEFAULT 0
);
`
	_, err := s.db.Exec(q)
	return err
}

// SaveSession upsert'ит единственную строку сессии.
func (s *Store) SaveSession(sess Session) error {
	_, err := s.db.Exec(`
INSERT INTO session (id, server_url, login, token, salt, last_revision, master_key_check, master_key_nonce)
VALUES (1, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  server_url=excluded.server_url,
  login=excluded.login,
  token=excluded.token,
  salt=excluded.salt,
  last_revision=excluded.last_revision,
  master_key_check=excluded.master_key_check,
  master_key_nonce=excluded.master_key_nonce
`, sess.ServerURL, sess.Login, sess.Token, sess.Salt, sess.LastRevision, sess.MasterKeyCheck, sess.MasterKeyNonce)
	return err
}

// LoadSession возвращает сессию или domain.ErrNotFound.
func (s *Store) LoadSession() (*Session, error) {
	var sess Session
	err := s.db.QueryRow(`
SELECT server_url, login, token, salt, last_revision, master_key_check, master_key_nonce
FROM session WHERE id = 1
`).Scan(&sess.ServerURL, &sess.Login, &sess.Token, &sess.Salt, &sess.LastRevision, &sess.MasterKeyCheck, &sess.MasterKeyNonce)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &sess, nil
}

// UpdateTokenAndRevision обновляет токен и последнюю ревизию синхронизации.
func (s *Store) UpdateTokenAndRevision(token string, rev int64) error {
	_, err := s.db.Exec(`UPDATE session SET token = ?, last_revision = ? WHERE id = 1`, token, rev)
	return err
}

// SetLastRevision обновляет только курсор синхронизации.
func (s *Store) SetLastRevision(rev int64) error {
	_, err := s.db.Exec(`UPDATE session SET last_revision = ? WHERE id = 1`, rev)
	return err
}

// LocalItem — запись vault с флагами грязной синхронизации.
type LocalItem struct {
	domain.VaultItem
	Dirty            bool
	ExpectedRevision int64
}

// UpsertLocal сохраняет запись локально и помечает её dirty для push.
func (s *Store) UpsertLocal(it LocalItem) error {
	updated := it.UpdatedAt.UTC().Format(time.RFC3339Nano)
	_, err := s.db.Exec(`
INSERT INTO items (id, type, payload, nonce, revision, deleted, updated_at, dirty, expected_revision)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  type=excluded.type,
  payload=excluded.payload,
  nonce=excluded.nonce,
  revision=excluded.revision,
  deleted=excluded.deleted,
  updated_at=excluded.updated_at,
  dirty=excluded.dirty,
  expected_revision=excluded.expected_revision
`, it.ID, string(it.Type), it.Payload, it.Nonce, it.Revision, boolToInt(it.Deleted), updated, boolToInt(it.Dirty), it.ExpectedRevision)
	return err
}

// ApplyRemote сливает серверную запись в локальную БД (сбрасывает dirty).
func (s *Store) ApplyRemote(it domain.VaultItem) error {
	updated := it.UpdatedAt.UTC().Format(time.RFC3339Nano)
	_, err := s.db.Exec(`
INSERT INTO items (id, type, payload, nonce, revision, deleted, updated_at, dirty, expected_revision)
VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?)
ON CONFLICT(id) DO UPDATE SET
  type=excluded.type,
  payload=excluded.payload,
  nonce=excluded.nonce,
  revision=excluded.revision,
  deleted=excluded.deleted,
  updated_at=excluded.updated_at,
  dirty=0,
  expected_revision=excluded.revision
`, it.ID, string(it.Type), it.Payload, it.Nonce, it.Revision, boolToInt(it.Deleted), updated, it.Revision)
	return err
}

// Get возвращает неудалённую локальную запись.
func (s *Store) Get(id string) (*LocalItem, error) {
	row := s.db.QueryRow(`
SELECT id, type, payload, nonce, revision, deleted, updated_at, dirty, expected_revision
FROM items WHERE id = ? AND deleted = 0
`, id)
	return scanItem(row)
}

// List возвращает все неудалённые локальные записи.
func (s *Store) List() ([]LocalItem, error) {
	rows, err := s.db.Query(`
SELECT id, type, payload, nonce, revision, deleted, updated_at, dirty, expected_revision
FROM items WHERE deleted = 0 ORDER BY updated_at DESC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LocalItem
	for rows.Next() {
		it, err := scanItemRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

// DirtyItems возвращает записи, ожидающие push.
func (s *Store) DirtyItems() ([]LocalItem, error) {
	rows, err := s.db.Query(`
SELECT id, type, payload, nonce, revision, deleted, updated_at, dirty, expected_revision
FROM items WHERE dirty = 1
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LocalItem
	for rows.Next() {
		it, err := scanItemRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

// MarkDeleted мягко удаляет запись локально и помечает dirty.
func (s *Store) MarkDeleted(id string) error {
	res, err := s.db.Exec(`
UPDATE items SET deleted = 1, dirty = 1, updated_at = ? WHERE id = ? AND deleted = 0
`, time.Now().UTC().Format(time.RFC3339Nano), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Clear очищает все локальные данные (logout).
func (s *Store) Clear() error {
	if _, err := s.db.Exec(`DELETE FROM items`); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM session`)
	return err
}

// ExportJSON — вспомогательный экспорт для отладки (зашифрованные payload).
func (s *Store) ExportJSON() ([]byte, error) {
	items, err := s.List()
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(items, "", "  ")
}

type scannable interface {
	Scan(dest ...any) error
}

func scanItem(row scannable) (*LocalItem, error) {
	var it LocalItem
	var typ string
	var deleted, dirty int
	var updated string
	err := row.Scan(&it.ID, &typ, &it.Payload, &it.Nonce, &it.Revision, &deleted, &updated, &dirty, &it.ExpectedRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	it.Type = domain.ItemType(typ)
	it.Deleted = deleted == 1
	it.Dirty = dirty == 1
	t, err := time.Parse(time.RFC3339Nano, updated)
	if err != nil {
		t, err = time.Parse(time.RFC3339, updated)
		if err != nil {
			return nil, fmt.Errorf("parse updated_at: %w", err)
		}
	}
	it.UpdatedAt = t
	return &it, nil
}

func scanItemRows(rows *sql.Rows) (*LocalItem, error) {
	return scanItem(rows)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
