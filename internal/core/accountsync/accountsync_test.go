package accountsync

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/northlighthq/windgate/internal/core/cloudsync"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/platform/keyring"
)

type memoryStore struct{ raw []byte }

func (m *memoryStore) Load(context.Context) ([]byte, error) {
	if m.raw == nil {
		return nil, cloudsync.ErrNoFile
	}

	return m.raw, nil
}

func (m *memoryStore) Save(_ context.Context, sealed []byte) error {
	m.raw = sealed
	return nil
}

type editingStore struct {
	*memoryStore
	edit func()
}

func (e editingStore) Load(ctx context.Context) ([]byte, error) {
	e.edit()
	return e.memoryStore.Load(ctx)
}

func TestMain(m *testing.M) {
	keyring.UseMemory()
	os.Exit(m.Run())
}

func device(t *testing.T, store *memoryStore, key cloudsync.Key) (*vault.Vault, *Syncer) {
	t.Helper()

	v, err := vault.OpenAt(filepath.Join(t.TempDir(), vault.FileName))

	if err != nil {
		t.Fatal(err)
	}

	account := &vault.Account{Provider: "test", Refresh: "token"}

	if err := v.SetSync(vault.SyncState{Account: account, KDF: key.KDF, Secret: key.Secret}); err != nil {
		t.Fatal(err)
	}

	syncer := New(v, nil)
	syncer.newStore = func(context.Context, string) cloudsync.Store { return store }
	return v, syncer
}

func TestSyncCopiesHostsToEveryDevice(t *testing.T) {
	store := &memoryStore{}
	key, err := cloudsync.NewKey("correct horse battery")

	if err != nil {
		t.Fatal(err)
	}

	desk, deskSync := device(t, store, key)
	laptop, laptopSync := device(t, store, key)

	if _, err := desk.SaveHost(vault.Host{Address: "desk.example"}); err != nil {
		t.Fatal(err)
	}

	if _, err := deskSync.Now(context.Background()); err != nil {
		t.Fatal(err)
	}

	if _, err := laptopSync.Now(context.Background()); err != nil {
		t.Fatal(err)
	}

	hosts := laptop.Snapshot().Hosts

	if len(hosts) != 1 || hosts[0].Address != "desk.example" {
		t.Fatalf("got %+v, want the desk host saved locally on the laptop", hosts)
	}

	if laptop.Sync().LastSync.IsZero() || laptop.Sync().Base == nil {
		t.Fatal("got no sync base, want one recorded after a clean sync")
	}
}

func TestEditDuringSyncIsKept(t *testing.T) {
	store := &memoryStore{}
	key, err := cloudsync.NewKey("correct horse battery")

	if err != nil {
		t.Fatal(err)
	}

	desk, deskSync := device(t, store, key)
	deskSync.newStore = func(context.Context, string) cloudsync.Store {
		return editingStore{memoryStore: store, edit: func() {
			if _, err := desk.SaveHost(vault.Host{Address: "typed.while.syncing"}); err != nil {
				t.Fatal(err)
			}
		}}
	}

	if _, err := deskSync.Now(context.Background()); err != nil {
		t.Fatal(err)
	}

	if hosts := desk.Snapshot().Hosts; len(hosts) != 1 {
		t.Fatalf("got %d hosts, want the edit made during the sync kept", len(hosts))
	}

	if deskSync.syncedAt == desk.Revision() {
		t.Fatal("got the edit marked as synced, want another sync pending")
	}
}
