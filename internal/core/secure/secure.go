package secure

import (
	"crypto/rand"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	KeySize  = chacha20poly1305.KeySize
	saltSize = 16

	maxTime    = 8
	maxMemory  = 256 * 1024
	maxThreads = 8
)

var (
	ErrDecrypt   = errors.New("secure: wrong password or damaged data")
	ErrBadParams = errors.New("secure: invalid key derivation parameters")
)

type KDF struct {
	Alg     string `json:"alg"`
	Salt    []byte `json:"salt"`
	Time    uint32 `json:"time"`
	Memory  uint32 `json:"memory"`
	Threads uint8  `json:"threads"`
}

func NewKDF(time, memoryKiB uint32) KDF {
	return KDF{Alg: "argon2id", Salt: Random(saltSize), Time: time, Memory: memoryKiB, Threads: 4}
}

func (kdf KDF) Key(password string) ([]byte, error) {
	if kdf.Alg != "argon2id" || len(kdf.Salt) < saltSize || kdf.Time == 0 || kdf.Time > maxTime || kdf.Memory < 8*1024 || kdf.Memory > maxMemory || kdf.Threads == 0 || kdf.Threads > maxThreads {
		return nil, ErrBadParams
	}

	return argon2.IDKey([]byte(password), kdf.Salt, kdf.Time, kdf.Memory, kdf.Threads, KeySize), nil
}

func Random(count int) []byte {
	data := make([]byte, count)

	if _, err := rand.Read(data); err != nil {
		panic(fmt.Sprintf("secure: no randomness: %v", err))
	}

	return data
}

func NewKey() []byte {
	return Random(KeySize)
}

func Seal(key, plain, aad []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(key)

	if err != nil {
		return nil, err
	}

	nonce := Random(aead.NonceSize())
	return aead.Seal(nonce, nonce, plain, aad), nil
}

func Open(key, sealed, aad []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(key)

	if err != nil {
		return nil, err
	}

	if len(sealed) < aead.NonceSize()+aead.Overhead() {
		return nil, ErrDecrypt
	}

	nonce, body := sealed[:aead.NonceSize()], sealed[aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, body, aad)

	if err != nil {
		return nil, ErrDecrypt
	}

	return plain, nil
}

func Wipe(data []byte) {
	for index := range data {
		data[index] = 0
	}
}
