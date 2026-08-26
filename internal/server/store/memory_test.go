package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/tkalexx/gophkeeper/internal/domain"
	"github.com/tkalexx/gophkeeper/internal/server/store"
)

func TestMemoryUserAndItems(t *testing.T) {
	ctx := context.Background()
	m := store.NewMemory()
	u := &domain.User{ID: uuid.NewString(), Login: "alice", PasswordHash: "h", Salt: []byte("0123456789abcdef"), CreatedAt: time.Now().UTC()}
	if err := m.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	if err := m.Create(ctx, u); err != domain.ErrAlreadyExists {
		t.Fatalf("got %v", err)
	}
	got, err := m.ByLogin(ctx, "alice")
	if err != nil || got.ID != u.ID {
		t.Fatalf("ByLogin: %v %+v", err, got)
	}
	if gu, err := m.GetUser(ctx, u.ID); err != nil || gu.Login != "alice" {
		t.Fatalf("GetUser: %v %+v", err, gu)
	}

	item := &domain.VaultItem{
		ID:      uuid.NewString(),
		Type:    domain.TypeLogin,
		Payload: []byte("ct"),
		Nonce:   []byte("nonce123456"),
	}
	if err := m.Upsert(ctx, u.ID, item, 0); err != nil {
		t.Fatal(err)
	}
	if item.Revision != 1 {
		t.Fatalf("revision=%d", item.Revision)
	}
	item.Payload = []byte("ct2")
	if err := m.Upsert(ctx, u.ID, item, 1); err != nil {
		t.Fatal(err)
	}
	if err := m.Upsert(ctx, u.ID, item, 1); err != domain.ErrConflict {
		t.Fatalf("want conflict, got %v", err)
	}
	list, err := m.ListSince(ctx, u.ID, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %d", err, len(list))
	}
	del, err := m.SoftDelete(ctx, u.ID, item.ID, item.Revision)
	if err != nil || !del.Deleted {
		t.Fatalf("delete: %v %+v", err, del)
	}
	if _, err := m.GetItem(ctx, u.ID, item.ID); err != domain.ErrNotFound {
		t.Fatalf("want not found after delete, got %v", err)
	}
	tombstones, err := m.ListSince(ctx, u.ID, 0)
	if err != nil || len(tombstones) != 1 || !tombstones[0].Deleted {
		t.Fatalf("tombstone: %v %+v", err, tombstones)
	}
	max, err := m.MaxRevision(ctx, u.ID)
	if err != nil || max < 1 {
		t.Fatalf("max rev %v %d", err, max)
	}
}
