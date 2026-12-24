package sshx

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/northlighthq/windgate/internal/core/vault"
)

type KeyKind int

const (
	KeyEd25519 KeyKind = iota
	KeyECDSA
	KeyRSA
)

var KeyKindLabels = []string{"Ed25519", "ECDSA", "RSA"}

var (
	ECDSASizes = []int{256, 384, 521}
	RSASizes   = []int{2048, 3072, 4096}
)

var curves = map[int]elliptic.Curve{
	256: elliptic.P256(),
	384: elliptic.P384(),
	521: elliptic.P521(),
}

var ErrKeySize = errors.New("unsupported key size")

func newKeyPair(kind KeyKind, bits int) (crypto.PublicKey, crypto.PrivateKey, error) {
	switch kind {
	case KeyECDSA:
		curve, ok := curves[bits]

		if !ok {
			return nil, nil, ErrKeySize
		}

		priv, err := ecdsa.GenerateKey(curve, rand.Reader)

		if err != nil {
			return nil, nil, err
		}

		return &priv.PublicKey, priv, nil
	case KeyRSA:
		if !slices.Contains(RSASizes, bits) {
			return nil, nil, ErrKeySize
		}

		priv, err := rsa.GenerateKey(rand.Reader, bits)

		if err != nil {
			return nil, nil, err
		}

		return &priv.PublicKey, priv, nil
	}

	return ed25519.GenerateKey(rand.Reader)
}

func GenerateKey(kind KeyKind, bits int, label, passphrase string) (vault.Key, error) {
	pub, priv, err := newKeyPair(kind, bits)

	if err != nil {
		return vault.Key{}, fmt.Errorf("sshx: generate key: %w", err)
	}

	var block *pem.Block

	if passphrase != "" {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(priv, label, []byte(passphrase))
	} else {
		block, err = ssh.MarshalPrivateKey(priv, label)
	}

	if err != nil {
		return vault.Key{}, err
	}

	sshPub, err := ssh.NewPublicKey(pub)

	if err != nil {
		return vault.Key{}, err
	}

	return vault.Key{
		Label:      label,
		Type:       sshPub.Type(),
		Private:    string(pem.EncodeToMemory(block)),
		Public:     strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))) + " " + label,
		Passphrase: passphrase,
	}, nil
}

func ImportKey(label string, pemData []byte, passphrase string) (vault.Key, error) {
	if sk, err := parseSK(pemData); !errors.Is(err, ErrNotSK) {
		if err != nil {
			return vault.Key{}, err
		}

		return vault.Key{
			Label:   label,
			Type:    sk.pub.Type(),
			Private: string(pemData),
			Public:  strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sk.pub))) + " " + label,
		}, nil
	}

	var signer ssh.Signer
	var err error

	if passphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase(pemData, []byte(passphrase))
	} else {
		signer, err = ssh.ParsePrivateKey(pemData)
	}

	if err != nil {
		return vault.Key{}, err
	}

	pub := signer.PublicKey()
	return vault.Key{
		Label:      label,
		Type:       pub.Type(),
		Private:    string(pemData),
		Public:     strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))) + " " + label,
		Passphrase: passphrase,
	}, nil
}

func IsPassphraseMissing(err error) bool {
	var pm *ssh.PassphraseMissingError
	return errors.As(err, &pm)
}

func ParseKey(key vault.Key, hooks Hooks) (ssh.Signer, error) {
	if IsSK(key.Type) {
		sk, err := parseSK([]byte(key.Private))

		if err != nil {
			return nil, err
		}

		return &skSigner{key: sk, notify: hooks.Progress}, nil
	}

	if key.Passphrase != "" {
		return ssh.ParsePrivateKeyWithPassphrase([]byte(key.Private), []byte(key.Passphrase))
	}

	signer, err := ssh.ParsePrivateKey([]byte(key.Private))

	if err == nil || !IsPassphraseMissing(err) {
		return signer, err
	}

	if hooks.KeyPassphrase != nil {
		pass, ok := hooks.KeyPassphrase(key)

		if !ok {
			return nil, errors.New("cancelled")
		}

		return ssh.ParsePrivateKeyWithPassphrase([]byte(key.Private), []byte(pass))
	}

	if hooks.AskPassword == nil {
		return nil, err
	}

	pass, ok := hooks.AskPassword(fmt.Sprintf("Passphrase for key %q", key.Label))

	if !ok {
		return nil, errors.New("cancelled")
	}

	return ssh.ParsePrivateKeyWithPassphrase([]byte(key.Private), []byte(pass))
}

func Fingerprint(public string) string {
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(public))

	if err != nil {
		return ""
	}

	return ssh.FingerprintSHA256(pub)
}

func CheckPassphrase(key vault.Key, passphrase string) error {
	_, err := ssh.ParsePrivateKeyWithPassphrase([]byte(key.Private), []byte(passphrase))
	return err
}

var ErrCertMismatch = errors.New("the certificate doesn't belong to this key")

func ParseCertificate(text string) (*ssh.Certificate, error) {
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(text))

	if err != nil {
		return nil, err
	}

	cert, ok := pub.(*ssh.Certificate)

	if !ok {
		return nil, errors.New("this file isn't an SSH certificate")
	}

	return cert, nil
}

func CheckCertificate(key vault.Key, text string) error {
	cert, err := ParseCertificate(text)

	if err != nil {
		return err
	}

	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(key.Public))

	if err != nil {
		return err
	}

	if string(cert.Key.Marshal()) != string(pub.Marshal()) {
		return ErrCertMismatch
	}

	return nil
}

func Signers(key vault.Key, hooks Hooks) ([]ssh.Signer, error) {
	signer, err := ParseKey(key, hooks)

	if err != nil {
		return nil, err
	}

	if key.Certificate == "" {
		return []ssh.Signer{signer}, nil
	}

	cert, err := ParseCertificate(key.Certificate)

	if err != nil {
		return []ssh.Signer{signer}, nil
	}

	certSigner, err := ssh.NewCertSigner(cert, signer)

	if err != nil {
		return []ssh.Signer{signer}, nil
	}

	return []ssh.Signer{certSigner, signer}, nil
}
