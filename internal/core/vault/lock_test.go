package vault

import (
	"path/filepath"
	"testing"
)

func TestLockWithoutPasswordAndUnlockOS(t *testing.T) {
	vault, err := OpenAt(filepath.Join(t.TempDir(), FileName))

	if err != nil {
		t.Fatal(err)
	}

	if _, err := vault.SaveHost(Host{Address: "example.com", Password: "secret"}); err != nil {
		t.Fatal(err)
	}

	if err := vault.Lock(); err != nil {
		t.Fatal(err)
	}

	if !vault.Locked() || len(vault.Snapshot().Hosts) != 0 {
		t.Fatal("locking must hide the data")
	}

	if err := vault.Unlock("anything"); err != ErrNoPassword {
		t.Fatalf("got %v, want ErrNoPassword", err)
	}

	if err := vault.UnlockOS(); err != nil {
		t.Fatal(err)
	}

	hosts := vault.Snapshot().Hosts

	if len(hosts) != 1 || hosts[0].Password != "secret" {
		t.Fatalf("unexpected hosts after unlock: %+v", hosts)
	}
}

func TestUnlockOSNeedsOSKey(t *testing.T) {
	vault, err := OpenAt(filepath.Join(t.TempDir(), FileName))

	if err != nil {
		t.Fatal(err)
	}

	if err := vault.SetPassword("", "a long master password"); err != nil {
		t.Fatal(err)
	}

	if err := vault.SetOSUnlock(false); err != nil {
		t.Fatal(err)
	}

	if err := vault.Lock(); err != nil {
		t.Fatal(err)
	}

	if err := vault.UnlockOS(); err != ErrNeedUnlock {
		t.Fatalf("got %v, want ErrNeedUnlock", err)
	}
}

func TestSetTriggers(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	vault, err := OpenAt(path)

	if err != nil {
		t.Fatal(err)
	}

	if err := vault.SetTriggers([]Trigger{{Pattern: "error", Color: TriggerRed, Notify: true}}); err != nil {
		t.Fatal(err)
	}

	again, err := OpenAt(path)

	if err != nil {
		t.Fatal(err)
	}

	got := again.Snapshot().Triggers

	if len(got) != 1 || got[0].ID == "" || got[0].Pattern != "error" || !got[0].Notify {
		t.Fatalf("triggers should be saved with an ID, got %+v", got)
	}

	if _, err := (Trigger{Pattern: " "}).Compile(); err != ErrEmptyPattern {
		t.Fatalf("an empty pattern should not compile, got %v", err)
	}
}
