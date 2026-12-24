package cloudsync

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/northlighthq/windgate/internal/core/secure"
	"github.com/northlighthq/windgate/internal/core/vault"
)

func host(id, address string) vault.Host {
	return vault.Host{ID: id, Address: address, Port: 22}
}

func data(hosts ...vault.Host) vault.Data {
	return vault.Data{Hosts: hosts}
}

func addresses(data vault.Data) map[string]string {
	byID := map[string]string{}

	for _, host := range data.Hosts {
		byID[host.ID] = host.Address
	}

	return byID
}

func TestMergeTakesOneSidedChanges(t *testing.T) {
	base := data(host("a", "a.old"), host("b", "b"), host("c", "c"))
	local := data(host("a", "a.new"), host("b", "b"), host("c", "c"), host("d", "d"))
	remote := data(host("a", "a.old"), host("c", "c.remote"), host("e", "e"))

	merged, conflicts := Merge(base, local, remote, "laptop")

	if len(conflicts) != 0 {
		t.Fatalf("got %d conflicts, want 0", len(conflicts))
	}

	got := addresses(merged)
	want := map[string]string{"a": "a.new", "c": "c.remote", "d": "d", "e": "e"}

	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	for id, address := range want {
		if got[id] != address {
			t.Fatalf("host %s: got %q, want %q", id, got[id], address)
		}
	}
}

func TestMergeReportsBothSidesEdited(t *testing.T) {
	base := data(host("a", "old"))
	local := data(host("a", "local"))
	remote := data(host("a", "remote"))

	merged, conflicts := Merge(base, local, remote, "laptop")

	if len(conflicts) != 1 || conflicts[0].Device != "laptop" || conflicts[0].Kind != KindHost {
		t.Fatalf("got %+v, want one host conflict from laptop", conflicts)
	}

	resolved, err := Resolve(merged, conflicts[0], true)

	if err != nil {
		t.Fatal(err)
	}

	if got := addresses(resolved)["a"]; got != "remote" {
		t.Fatalf("got %q, want remote", got)
	}
}

func TestMergeReportsEditAgainstDelete(t *testing.T) {
	base := data(host("a", "old"))
	local := data()
	remote := data(host("a", "edited"))

	merged, conflicts := Merge(base, local, remote, "laptop")

	if len(conflicts) != 1 || !conflicts[0].LocalDeleted() {
		t.Fatalf("got %+v, want one conflict with local deleted", conflicts)
	}

	resolved, err := Resolve(merged, conflicts[0], false)

	if err != nil {
		t.Fatal(err)
	}

	if len(resolved.Hosts) != 0 {
		t.Fatalf("got %d hosts, want 0", len(resolved.Hosts))
	}
}

func TestMergeIgnoresLastUsed(t *testing.T) {
	later := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	local := host("a", "a")
	remote := host("a", "a")
	remote.LastUsed = later

	merged, conflicts := Merge(data(host("a", "a")), data(local), data(remote), "laptop")

	if len(conflicts) != 0 {
		t.Fatalf("got %d conflicts, want 0", len(conflicts))
	}

	if !merged.Hosts[0].LastUsed.Equal(later) {
		t.Fatalf("got %v, want %v", merged.Hosts[0].LastUsed, later)
	}
}

func TestMergeFolders(t *testing.T) {
	got := mergeSet([]string{"keep", "gone"}, []string{"keep", "gone", "mine"}, []string{"keep", "theirs"})
	want := []string{"keep", "mine", "theirs"}

	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	for position := range want {
		if got[position] != want[position] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

type memoryStore struct{ raw []byte }

func (memoryStore *memoryStore) Load(context.Context) ([]byte, error) {
	if memoryStore.raw == nil {
		return nil, ErrNoFile
	}

	return memoryStore.raw, nil
}

func (memoryStore *memoryStore) Save(_ context.Context, sealed []byte) error {
	memoryStore.raw = sealed
	return nil
}

func TestRunRoundTripAndWrongPassword(t *testing.T) {
	store := &memoryStore{}
	key, err := NewKey("correct horse")

	if err != nil {
		t.Fatal(err)
	}

	if _, err := Run(context.Background(), store, key, "desk", data(host("a", "secret.example")), vault.SyncState{}, nil); err != nil {
		t.Fatal(err)
	}

	if bytes.Contains(store.raw, []byte("secret.example")) || bytes.Contains(store.raw, []byte("desk")) {
		t.Fatal("sealed file leaks plaintext")
	}

	reopened, err := KeyFor(store.raw, "correct horse")

	if err != nil {
		t.Fatal(err)
	}

	result, err := Run(context.Background(), store, reopened, "laptop", data(host("b", "b")), vault.SyncState{}, nil)

	if err != nil {
		t.Fatal(err)
	}

	if got := addresses(result.Merged); got["a"] != "secret.example" || got["b"] != "b" {
		t.Fatalf("got %v, want both hosts", got)
	}

	if _, err := KeyFor(store.raw, "wrong"); !errors.Is(err, secure.ErrDecrypt) {
		t.Fatalf("got %v, want ErrDecrypt", err)
	}
}

func TestRunAppliesChoices(t *testing.T) {
	store := &memoryStore{}
	key, err := NewKey("correct horse")

	if err != nil {
		t.Fatal(err)
	}

	base := data(host("a", "old"))
	state := vault.SyncState{Base: &base}

	if _, err := Run(context.Background(), store, key, "laptop", data(host("a", "remote")), state, nil); err != nil {
		t.Fatal(err)
	}

	result, err := Run(context.Background(), store, key, "desk", data(host("a", "local")), state, nil)

	if err != nil || len(result.Conflicts) != 1 {
		t.Fatalf("got %v and %d conflicts, want one conflict", err, len(result.Conflicts))
	}

	fields := result.Conflicts[0].Fields()

	if len(fields) != 1 || fields[0].Name != "Address" || fields[0].Local != "local" || fields[0].Remote != "remote" {
		t.Fatalf("got %+v, want the address change", fields)
	}

	result, err = Run(context.Background(), store, key, "desk", data(host("a", "local")), state, Choices{result.Conflicts[0].Key(): false})

	if err != nil || len(result.Conflicts) != 0 {
		t.Fatalf("got %v and %d conflicts, want none", err, len(result.Conflicts))
	}

	remote, err := Unseal(store.raw, key)

	if err != nil {
		t.Fatal(err)
	}

	if got := addresses(remote.Data)["a"]; got != "local" {
		t.Fatalf("got %q uploaded, want local", got)
	}
}
