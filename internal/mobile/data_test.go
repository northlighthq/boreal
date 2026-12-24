package mobile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/platform/keyring"
)

func TestMain(m *testing.M) {
	keyring.UseMemory()
	os.Exit(m.Run())
}

func TestDataFollowsTheVaultAndIsForgotten(t *testing.T) {
	store, err := vault.OpenAt(filepath.Join(t.TempDir(), vault.FileName))

	if err != nil {
		t.Fatal(err)
	}

	app := &App{vault: store}

	if len(app.Data().Hosts) != 0 {
		t.Fatal("a new vault has no hosts")
	}

	first := app.Data()

	if _, err := store.SaveHost(vault.Host{Label: "web", Address: "10.0.0.1", Password: "secret"}); err != nil {
		t.Fatal(err)
	}

	if got := app.Data().Hosts; len(got) != 1 || got[0].Label != "web" {
		t.Fatalf("a saved host must show up on the next read, got %+v", got)
	}

	if len(first.Hosts) != 0 {
		t.Fatal("an earlier read changed under the caller")
	}

	app.forgetData()

	if app.data.Hosts != nil || app.dataOK {
		t.Fatal("forgetting must drop the cached hosts and their passwords")
	}
}
