package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeVault(t *testing.T, dir, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, vaultFile), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func asideFolders(t *testing.T, base string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(base, appDir+"-*"))

	if err != nil {
		t.Fatal(err)
	}

	return found
}

func TestMigrateMovesBoreal(t *testing.T) {
	base := isolateConfigBase(t)
	writeSettings(t, filepath.Join(base, "Boreal"), "boreal")

	if err := Migrate(); err != nil {
		t.Fatal(err)
	}

	if got := readSettings(t, filepath.Join(base, appDir)); got != "boreal" {
		t.Fatalf("got settings %q, want boreal", got)
	}

	if exists(filepath.Join(base, "Boreal")) {
		t.Fatal("got the boreal folder still present, want it moved")
	}
}

func TestMigrateKeepsWindgateWithVault(t *testing.T) {
	base := isolateConfigBase(t)
	writeSettings(t, filepath.Join(base, appDir), "windgate")
	writeVault(t, filepath.Join(base, appDir), "windgate")
	writeSettings(t, filepath.Join(base, "Boreal"), "boreal")
	writeVault(t, filepath.Join(base, "Boreal"), "boreal")

	if err := Migrate(); err != nil {
		t.Fatal(err)
	}

	if got := readSettings(t, filepath.Join(base, appDir)); got != "windgate" {
		t.Fatalf("got settings %q, want windgate", got)
	}

	if got := readSettings(t, filepath.Join(base, "Boreal")); got != "boreal" {
		t.Fatalf("got boreal settings %q, want them untouched", got)
	}
}

func TestMigrateReplacesWindgateWithoutVault(t *testing.T) {
	base := isolateConfigBase(t)
	writeSettings(t, filepath.Join(base, appDir), "empty")
	writeSettings(t, filepath.Join(base, "Boreal"), "boreal")
	writeVault(t, filepath.Join(base, "Boreal"), "boreal")

	if err := Migrate(); err != nil {
		t.Fatal(err)
	}

	if got := readSettings(t, filepath.Join(base, appDir)); got != "boreal" {
		t.Fatalf("got settings %q, want boreal", got)
	}

	aside := asideFolders(t, base)

	if len(aside) != 1 || readSettings(t, aside[0]) != "empty" {
		t.Fatalf("got set aside folders %v, want the empty windgate folder kept once", aside)
	}
}

func TestMigrateDoesNothingWithoutBoreal(t *testing.T) {
	base := isolateConfigBase(t)

	if err := Migrate(); err != nil {
		t.Fatal(err)
	}

	if exists(filepath.Join(base, appDir)) {
		t.Fatal("got a windgate folder, want none created")
	}
}
