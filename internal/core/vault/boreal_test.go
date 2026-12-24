package vault

import (
	"os"
	"path/filepath"
	"testing"
)

const borealPassword = "correct horse battery"

func openBorealCopy(t *testing.T) (*Vault, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "boreal-password.vault"))

	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "vault.dat")

	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	vault, err := OpenAt(path)

	if err != nil {
		t.Fatalf("open boreal vault: %v", err)
	}

	return vault, path
}

func TestBorealVaultUnlocksWithItsPassword(t *testing.T) {
	vault, _ := openBorealCopy(t)

	if err := vault.Unlock(borealPassword); err != nil {
		t.Fatalf("unlock boreal vault: %v", err)
	}

	hosts := vault.Snapshot().Hosts

	if len(hosts) != 1 || hosts[0].Label != "boreal-pass" {
		t.Fatalf("got hosts %+v, want boreal-pass", hosts)
	}
}

func TestBorealVaultStillUnlocksAfterUpgrade(t *testing.T) {
	vault, path := openBorealCopy(t)

	if err := vault.Unlock(borealPassword); err != nil {
		t.Fatalf("unlock boreal vault: %v", err)
	}

	again, err := OpenAt(path)

	if err != nil {
		t.Fatalf("reopen upgraded vault: %v", err)
	}

	if err := again.Unlock(borealPassword); err != nil {
		t.Fatalf("unlock upgraded vault: %v", err)
	}

	if got := again.env.Format; got != fileFormat {
		t.Fatalf("got format %q, want %q", got, fileFormat)
	}
}
