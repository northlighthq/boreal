package backup

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/northlighthq/windgate/internal/core/secure"
	"github.com/northlighthq/windgate/internal/core/vault"
)

const testPassword = "a long enough password"

func TestRoundTrip(t *testing.T) {
	data := vault.Data{Hosts: []vault.Host{{ID: "h1", Address: "example.com"}}}
	raw, err := Export(data, Selection{Hosts: true}, testPassword)

	if err != nil {
		t.Fatal(err)
	}

	var saved file

	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}

	if saved.Format != fileFormat || saved.Version != fileVersion {
		t.Fatalf("wrote %s v%d", saved.Format, saved.Version)
	}

	got, err := Import(raw, testPassword)

	if err != nil {
		t.Fatal(err)
	}

	if len(got.Hosts) != 1 || got.Hosts[0].Address != "example.com" {
		t.Fatalf("unexpected hosts: %+v", got.Hosts)
	}
}

func TestLegacyImport(t *testing.T) {
	for _, format := range []string{borealFormat} {
		t.Run(format, func(t *testing.T) {
			plain, _ := json.Marshal(vault.Data{Snippets: []vault.Snippet{{ID: "s1", Command: "uptime"}}})
			kdf := secure.NewKDF(1, 8*1024)
			key, err := kdf.Key(testPassword)

			if err != nil {
				t.Fatal(err)
			}

			sealed, err := secure.Seal(key, plain, formatAAD[format])

			if err != nil {
				t.Fatal(err)
			}

			raw, _ := json.Marshal(file{Format: format, Version: 1, Created: time.Now(), KDF: kdf, Data: sealed})
			got, err := Import(raw, testPassword)

			if err != nil {
				t.Fatal(err)
			}

			if len(got.Snippets) != 1 || got.Snippets[0].Command != "uptime" {
				t.Fatalf("got snippets %+v, want one uptime snippet", got.Snippets)
			}
		})
	}
}
