package sshx

import (
	"errors"
	"testing"

	"github.com/northlighthq/windgate/internal/core/vault"
)

func TestGenerateKeyParsesBackForEveryKind(t *testing.T) {
	cases := []struct {
		kind     KeyKind
		bits     int
		wantType string
	}{
		{KeyEd25519, 0, "ssh-ed25519"},
		{KeyECDSA, 256, "ecdsa-sha2-nistp256"},
		{KeyECDSA, 384, "ecdsa-sha2-nistp384"},
		{KeyECDSA, 521, "ecdsa-sha2-nistp521"},
		{KeyRSA, 2048, "ssh-rsa"},
		{KeyRSA, 3072, "ssh-rsa"},
		{KeyRSA, 4096, "ssh-rsa"},
	}

	for _, tc := range cases {
		kind, wantType := tc.kind, tc.wantType

		for _, passphrase := range []string{"", "correct horse"} {
			key, err := GenerateKey(kind, tc.bits, "test", passphrase)

			if err != nil {
				t.Fatalf("%s: generate: %v", KeyKindLabels[kind], err)
			}

			if key.Type != wantType {
				t.Errorf("%s: got type %q, want %q", KeyKindLabels[kind], key.Type, wantType)
			}

			signer, err := ParseKey(vault.Key{Private: key.Private, Passphrase: passphrase}, Hooks{})

			if err != nil {
				t.Fatalf("%s: parse back: %v", KeyKindLabels[kind], err)
			}

			if Fingerprint(key.Public) == "" || signer.PublicKey().Type() != wantType {
				t.Errorf("%s: public key doesn't match the private key", KeyKindLabels[kind])
			}
		}
	}
}

func TestGenerateKeyRefusesUnknownSizes(t *testing.T) {
	for _, tc := range []struct {
		kind KeyKind
		bits int
	}{{KeyECDSA, 224}, {KeyRSA, 1024}} {
		if _, err := GenerateKey(tc.kind, tc.bits, "test", ""); !errors.Is(err, ErrKeySize) {
			t.Errorf("%s %d: got %v, want ErrKeySize", KeyKindLabels[tc.kind], tc.bits, err)
		}
	}
}
