package store

import (
	"context"
	"sync"
	"time"

	"github.com/tkalexx/gophkeeper/internal/domain"
)

// Memory — in-memory реализация UserRepository и ItemRepository для тестов и демо.
type Memory struct {
	mu    sync.RWMutex
	users map[string]*domain.User                 // по логину
	byID  map[string]*domain.User                 // по id
	items map[string]map[string]*domain.VaultItem // userID -> itemID -> item
	rev   map[string]int64                        // userID -> max revision
}

// NewMemory создаёт пустое memory-хранилище.
func NewMemory() *Memory {
	return &Memory{
		users: make(map[string]*domain.User),
		byID:  make(map[string]*domain.User),
		items: make(map[string]map[string]*domain.VaultItem),
		rev:   make(map[string]int64),
	}
}

// Create реализует UserRepository.
func (m *Memory) Create(_ context.Context, user *domain.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[user.Login]; ok {
		return domain.ErrAlreadyExists
	}
	cp := *user
	m.users[user.Login] = &cp
	m.byID[user.ID] = &cp
	return nil
}

// ByLogin реализует UserRepository.
func (m *Memory) ByLogin(_ context.Context, login string) (*domain.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.users[login]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}

// GetUser реализует UserRepository.
func (m *Memory) GetUser(_ context.Context, id string) (*domain.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}

func (m *Memory) nextRev(userID string) int64 {
	m.rev[userID]++
	return m.rev[userID]
}

// Upsert реализует ItemRepository.
func (m *Memory) Upsert(_ context.Context, userID string, item *domain.VaultItem, expectedRevision int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.items[userID] == nil {
		m.items[userID] = make(map[string]*domain.VaultItem)
	}
	if existing, ok := m.items[userID][item.ID]; ok {
		if expectedRevision >= 0 && existing.Revision != expectedRevision {
			return domain.ErrConflict
		}
	} else if expectedRevision > 0 {
		return domain.ErrConflict
	}
	cp := *item
	cp.UserID = userID
	cp.Revision = m.nextRev(userID)
	cp.UpdatedAt = time.Now().UTC()
	m.items[userID][item.ID] = &cp
	*item = cp
	return nil
}

// GetItem реализует ItemRepository.
func (m *Memory) GetItem(_ context.Context, userID, id string) (*domain.VaultItem, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	items := m.items[userID]
	if items == nil {
		return nil, domain.ErrNotFound
	}
	it, ok := items[id]
	if !ok || it.Deleted {
		return nil, domain.ErrNotFound
	}
	cp := *it
	return &cp, nil
}

// ListSince реализует ItemRepository.
func (m *Memory) ListSince(_ context.Context, userID string, since int64) ([]domain.VaultItem, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []domain.VaultItem
	for _, it := range m.items[userID] {
		if it.Revision > since {
			out = append(out, *it)
		}
	}
	return out, nil
}

// SoftDelete реализует ItemRepository.
func (m *Memory) SoftDelete(_ context.Context, userID, id string, expectedRevision int64) (*domain.VaultItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := m.items[userID]
	if items == nil {
		return nil, domain.ErrNotFound
	}
	it, ok := items[id]
	if !ok || it.Deleted {
		return nil, domain.ErrNotFound
	}
	if expectedRevision >= 0 && it.Revision != expectedRevision {
		return nil, domain.ErrConflict
	}
	it.Deleted = true
	it.Revision = m.nextRev(userID)
	it.UpdatedAt = time.Now().UTC()
	cp := *it
	return &cp, nil
}

// MaxRevision реализует ItemRepository.
func (m *Memory) MaxRevision(_ context.Context, userID string) (int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.rev[userID], nil
}
