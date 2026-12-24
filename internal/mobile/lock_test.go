package mobile

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/vault"
)

func TestLockIfAway(t *testing.T) {
	store, err := vault.OpenAt(filepath.Join(t.TempDir(), vault.FileName))

	if err != nil {
		t.Fatal(err)
	}

	app := &App{vault: store, settings: config.Settings{LockAfter: 5}}
	now := time.Unix(10_000, 0)
	app.hiddenAt = now.Add(-10 * time.Minute)
	app.lockIfAway(now)

	if store.Locked() {
		t.Fatal("a vault without a master password can't lock")
	}

	if err := store.SetPassword("", "correct horse battery"); err != nil {
		t.Fatal(err)
	}

	app.hiddenAt = now.Add(-time.Minute)
	app.lockIfAway(now)

	if store.Locked() {
		t.Fatal("a short trip to the background must not lock")
	}

	app.settings.LockAfter = 0
	app.hiddenAt = now.Add(-time.Hour)
	app.lockIfAway(now)

	if store.Locked() {
		t.Fatal("Never must not lock")
	}

	app.settings.LockAfter = 5
	app.lockIfAway(now)

	if !store.Locked() {
		t.Fatal("coming back after the limit must lock the vault")
	}
}
