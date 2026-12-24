package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateReportsAndUndoesWhenBorealIsInUse(t *testing.T) {
	base := isolateConfigBase(t)
	writeSettings(t, filepath.Join(base, appDir), "empty")
	writeSettings(t, filepath.Join(base, "Boreal"), "boreal")
	writeVault(t, filepath.Join(base, "Boreal"), "boreal")

	held, err := os.Open(filepath.Join(base, "Boreal", vaultFile))

	if err != nil {
		t.Fatal(err)
	}

	defer held.Close()

	var moved *MigrateError

	if err := Migrate(); !errors.As(err, &moved) {
		t.Fatalf("got error %v, want a MigrateError", err)
	}

	if got := readSettings(t, filepath.Join(base, appDir)); got != "empty" {
		t.Fatalf("got settings %q, want the windgate folder put back", got)
	}

	if got := readSettings(t, filepath.Join(base, "Boreal")); got != "boreal" {
		t.Fatalf("got boreal settings %q, want them untouched", got)
	}

	if aside := asideFolders(t, base); len(aside) != 0 {
		t.Fatalf("got set aside folders %v, want none left", aside)
	}
}
