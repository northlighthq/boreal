package sshx

import (
	"testing"

	"github.com/northlighthq/boreal/internal/core/vault"
)

func TestGenerateKeyParsesBackForEveryKind(t *testing.T) {
	wantTypes := map[KeyKind]string{
		KeyEd25519: "ssh-ed25519",
		KeyECDSA:   "ecdsa-sha2-nistp256",
		KeyRSA:     "ssh-rsa",
	}

	for kind, wantType := range wantTypes {
		for _, passphrase := range []string{"", "correct horse"} {
			key, err := GenerateKey(kind, "test", passphrase)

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
