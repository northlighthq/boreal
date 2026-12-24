package sshx

import (
	"bytes"
	"encoding/asn1"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"io"
	"math/big"

	"golang.org/x/crypto/ssh"

	"github.com/northlighthq/windgate/internal/platform/webauthn"
)

const (
	opensshMagic   = "openssh-key-v1\x00"
	opensshPEM     = "OPENSSH PRIVATE KEY"
	cipherNone     = "none"
	skUserVerify   = 0x04
	authDataPrefix = 37
)

var (
	ErrNotSK          = errors.New("not a hardware key")
	errSKEncrypted    = errors.New("hardware key files with a passphrase aren't supported: remove it with ssh-keygen -p, the token already protects the key")
	errSKMalformed    = errors.New("the hardware key file is damaged")
	errSKShortReply   = errors.New("the security key returned an incomplete signature")
	errSKUnknownCurve = errors.New("unsupported security key type")
)

type skKey struct {
	pub         ssh.PublicKey
	application string
	flags       byte
	handle      []byte
}

type skSigner struct {
	key    skKey
	notify func(string)
}

func IsSK(keyType string) bool {
	return keyType == ssh.KeyAlgoSKED25519 || keyType == ssh.KeyAlgoSKECDSA256
}

func parseSK(pemData []byte) (skKey, error) {
	block, _ := pem.Decode(pemData)

	if block == nil || block.Type != opensshPEM || !bytes.HasPrefix(block.Bytes, []byte(opensshMagic)) {
		return skKey{}, ErrNotSK
	}

	fields := &reader{pending: block.Bytes[len(opensshMagic):]}
	cipher, kdf := fields.bytes(), fields.bytes()
	fields.bytes()
	count := fields.u32()
	pubBlob := fields.bytes()
	priv := fields.bytes()

	if fields.err != nil || count != 1 {
		return skKey{}, errSKMalformed
	}

	pub, err := ssh.ParsePublicKey(pubBlob)

	if err != nil || !IsSK(pub.Type()) {
		return skKey{}, ErrNotSK
	}

	if string(cipher) != cipherNone || string(kdf) != cipherNone {
		return skKey{}, errSKEncrypted
	}

	private := &reader{pending: priv}
	check1, check2 := private.u32(), private.u32()

	if check1 != check2 {
		return skKey{}, errSKMalformed
	}

	typ := string(private.bytes())

	switch typ {
	case ssh.KeyAlgoSKED25519:
		private.bytes()
	case ssh.KeyAlgoSKECDSA256:
		private.bytes()
		private.bytes()
	default:
		return skKey{}, errSKUnknownCurve
	}

	key := skKey{pub: pub, application: string(private.bytes()), flags: private.byte(), handle: private.bytes()}

	if private.err != nil || key.application == "" || len(key.handle) == 0 {
		return skKey{}, errSKMalformed
	}

	return key, nil
}

func (signer *skSigner) PublicKey() ssh.PublicKey {
	return signer.key.pub
}

func (signer *skSigner) Sign(_ io.Reader, data []byte) (*ssh.Signature, error) {
	if signer.notify != nil {
		signer.notify("Touch your security key to sign in…")
	}

	assertion, err := webauthn.Assert(webauthn.Request{
		RPID:       signer.key.application,
		ClientData: data,
		Credential: signer.key.handle,
		Verify:     signer.key.flags&skUserVerify != 0,
	})

	if err != nil {
		return nil, err
	}

	return skSignature(signer.key.pub.Type(), assertion.AuthData, assertion.Signature)
}

func skSignature(keyType string, authData, sig []byte) (*ssh.Signature, error) {
	if len(authData) < authDataPrefix {
		return nil, errSKShortReply
	}

	blob := sig

	if keyType == ssh.KeyAlgoSKECDSA256 {
		var rs struct{ R, S *big.Int }

		if _, err := asn1.Unmarshal(sig, &rs); err != nil {
			return nil, errSKShortReply
		}

		blob = ssh.Marshal(rs)
	}

	rest := make([]byte, 5)
	rest[0] = authData[32]
	copy(rest[1:], authData[33:37])
	return &ssh.Signature{Format: keyType, Blob: blob, Rest: rest}, nil
}

type reader struct {
	pending []byte
	err     error
}

func (reader *reader) u32() uint32 {
	if reader.err != nil || len(reader.pending) < 4 {
		reader.err = errSKMalformed
		return 0
	}

	value := binary.BigEndian.Uint32(reader.pending)
	reader.pending = reader.pending[4:]
	return value
}

func (reader *reader) byte() byte {
	if reader.err != nil || len(reader.pending) < 1 {
		reader.err = errSKMalformed
		return 0
	}

	value := reader.pending[0]
	reader.pending = reader.pending[1:]
	return value
}

func (reader *reader) bytes() []byte {
	count := reader.u32()

	if reader.err != nil || uint32(len(reader.pending)) < count {
		reader.err = errSKMalformed
		return nil
	}

	value := reader.pending[:count]
	reader.pending = reader.pending[count:]
	return value
}
