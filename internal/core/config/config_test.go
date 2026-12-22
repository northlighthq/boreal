package config

import (
	"os"
	"path/filepath"
	"testing"
)

func isolateConfigBase(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)

	base, err := os.UserConfigDir()

	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}

	return base
}

func writeSettings(t *testing.T, dir, content string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readSettings(t *testing.T, dir string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, settingsFile))

	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

func TestDirMovesLegacyFolders(t *testing.T) {
	for _, legacy := range legacyDirs {
		t.Run(legacy, func(t *testing.T) {
			base := isolateConfigBase(t)
			writeSettings(t, filepath.Join(base, legacy), legacy)

			dir, err := Dir()

			if err != nil {
				t.Fatal(err)
			}

			if got, want := dir, filepath.Join(base, appDir); got != want {
				t.Fatalf("got dir %q, want %q", got, want)
			}

			if got := readSettings(t, dir); got != legacy {
				t.Fatalf("got settings %q, want %q", got, legacy)
			}

			if _, err := os.Stat(filepath.Join(base, legacy)); !os.IsNotExist(err) {
				t.Fatalf("got legacy folder still present, want it moved")
			}
		})
	}
}

func TestDirPrefersBorealOverPlatty(t *testing.T) {
	base := isolateConfigBase(t)
	writeSettings(t, filepath.Join(base, "Boreal"), "boreal")
	writeSettings(t, filepath.Join(base, "Platty"), "platty")

	dir, err := Dir()

	if err != nil {
		t.Fatal(err)
	}

	if got := readSettings(t, dir); got != "boreal" {
		t.Fatalf("got settings %q, want boreal", got)
	}
}

func TestDirKeepsExistingFolder(t *testing.T) {
	base := isolateConfigBase(t)
	writeSettings(t, filepath.Join(base, appDir), "windgate")
	writeSettings(t, filepath.Join(base, "Boreal"), "boreal")

	dir, err := Dir()

	if err != nil {
		t.Fatal(err)
	}

	if got := readSettings(t, dir); got != "windgate" {
		t.Fatalf("got settings %q, want windgate", got)
	}

	if got := readSettings(t, filepath.Join(base, "Boreal")); got != "boreal" {
		t.Fatalf("got legacy settings %q, want them untouched", got)
	}
}
