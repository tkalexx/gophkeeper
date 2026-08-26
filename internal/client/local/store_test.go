package local_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/tkalexx/gophkeeper/internal/client/local"
	"github.com/tkalexx/gophkeeper/internal/domain"
)

func TestStoreSessionAndItems(t *testing.T) {
	dir := t.TempDir()
	st, err := local.New(filepath.Join(dir, "vault.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	sess := local.Session{
		ServerURL:      "http://localhost:8080",
		Login:          "alice",
		Token:          "tok",
		Salt:           []byte("saltsaltsaltsalt"),
		MasterKeyCheck: []byte("check"),
		MasterKeyNonce: []byte("nonce"),
	}
	if err := st.SaveSession(sess); err != nil {
		t.Fatal(err)
	}
	got, err := st.LoadSession()
	if err != nil || got.Login != "alice" {
		t.Fatalf("%v %+v", err, got)
	}

	it := local.LocalItem{
		VaultItem: domain.VaultItem{
			ID:        "id-1",
			Type:      domain.TypeText,
			Payload:   []byte("p"),
			Nonce:     []byte("n"),
			UpdatedAt: time.Now().UTC(),
		},
		Dirty: true,
	}
	if err := st.UpsertLocal(it); err != nil {
		t.Fatal(err)
	}
	list, err := st.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %d", err, len(list))
	}
	dirty, err := st.DirtyItems()
	if err != nil || len(dirty) != 1 {
		t.Fatalf("dirty %v %d", err, len(dirty))
	}
	remote := it.VaultItem
	remote.Revision = 5
	if err := st.ApplyRemote(remote); err != nil {
		t.Fatal(err)
	}
	dirty, err = st.DirtyItems()
	if err != nil || len(dirty) != 0 {
		t.Fatalf("expected clean, got %d", len(dirty))
	}
	if err := st.MarkDeleted("id-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Get("id-1"); err != domain.ErrNotFound {
		t.Fatalf("want not found, got %v", err)
	}
	if err := st.SetLastRevision(9); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateTokenAndRevision("tok2", 10); err != nil {
		t.Fatal(err)
	}
	sess2, err := st.LoadSession()
	if err != nil || sess2.Token != "tok2" || sess2.LastRevision != 10 {
		t.Fatalf("%v %+v", err, sess2)
	}
	if _, err := st.ExportJSON(); err != nil {
		t.Fatal(err)
	}
	if err := st.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadSession(); err != domain.ErrNotFound {
		t.Fatalf("want not found session, got %v", err)
	}
}
