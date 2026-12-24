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

func TestUnknownUploadAnimationFallsBack(t *testing.T) {
	settings := Defaults()

	for saved, want := range map[string]string{"": UploadGlow, "sparkles": UploadGlow, UploadNone: UploadNone, UploadWave: UploadWave} {
		settings.UploadEffect = saved

		if got := settings.sanitized().UploadEffect; got != want {
			t.Errorf("got %q for %q, want %q", got, saved, want)
		}
	}
}
