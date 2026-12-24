package desktop

import (
	"path/filepath"
	"testing"

	"github.com/northlighthq/windgate/internal/core/vault"
)

func TestWindowsHelloSetting(t *testing.T) {
	store, err := vault.OpenAt(filepath.Join(t.TempDir(), "vault.dat"))

	if err != nil {
		t.Fatal(err)
	}

	if !store.OSUnlock() {
		t.Skip("no system key store here")
	}

	app := &App{vault: store}
	app.autoLock.helloReady.Store(true)
	app.settings.WindowsHello = true

	if !app.canHello() || !app.CanLock() {
		t.Fatal("Windows Hello should unlock and allow locking when it's on")
	}

	app.settings.WindowsHello = false

	if app.canHello() {
		t.Fatal("Windows Hello should not be offered when it's off")
	}

	if app.CanLock() {
		t.Fatal("without Windows Hello or a password, Windgate must not lock: it couldn't open again")
	}

	if !store.OSUnlock() {
		t.Fatal("turning Windows Hello off must not change how the vault is stored")
	}
}
