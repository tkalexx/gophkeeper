// Package store определяет интерфейсы и реализации хранилища сервера.
package store

import (
	"context"

	"github.com/tkalexx/gophkeeper/internal/domain"
)

// UserRepository сохраняет учётные записи пользователей.
type UserRepository interface {
	// Create добавляет нового пользователя. При дубликате логина — domain.ErrAlreadyExists.
	Create(ctx context.Context, user *domain.User) error
	// ByLogin возвращает пользователя по логину или domain.ErrNotFound.
	ByLogin(ctx context.Context, login string) (*domain.User, error)
	// GetUser возвращает пользователя по ID или domain.ErrNotFound.
	GetUser(ctx context.Context, id string) (*domain.User, error)
}

// ItemRepository сохраняет зашифрованные записи хранилища и ревизии синхронизации.
type ItemRepository interface {
	// Upsert создаёт или обновляет запись пользователя.
	// Если expectedRevision >= 0, существующая ревизия должна совпасть, иначе domain.ErrConflict.
	// При expectedRevision < 0 оптимистичная проверка пропускается (создание или принудительная запись при sync).
	Upsert(ctx context.Context, userID string, item *domain.VaultItem, expectedRevision int64) error
	// GetItem возвращает запись пользователя или domain.ErrNotFound.
	GetItem(ctx context.Context, userID, id string) (*domain.VaultItem, error)
	// ListSince возвращает записи с revision > since (включая tombstone).
	ListSince(ctx context.Context, userID string, since int64) ([]domain.VaultItem, error)
	// SoftDelete помечает запись удалённой и увеличивает revision.
	SoftDelete(ctx context.Context, userID, id string, expectedRevision int64) (*domain.VaultItem, error)
	// MaxRevision возвращает максимальную ревизию пользователя (0, если записей нет).
	MaxRevision(ctx context.Context, userID string) (int64, error)
}
