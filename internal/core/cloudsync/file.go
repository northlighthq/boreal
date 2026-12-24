package cloudsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/northlighthq/windgate/internal/core/secure"
	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	FileName      = "windgate-sync.vault"
	formatName    = "windgate-sync"
	formatVersion = 1
	kdfTime       = 4
	kdfMemory     = 128 * 1024
)

var (
	ErrNotSyncFile  = errors.New("cloudsync: not a windgate sync file")
	ErrNewerVersion = errors.New("cloudsync: sync file was written by a newer windgate")
	ErrNoFile       = errors.New("cloudsync: nothing synced yet")
)

type Store interface {
	Load(ctx context.Context) ([]byte, error)
	Save(ctx context.Context, sealed []byte) error
}

type Snapshot struct {
	Device string     `json:"device"`
	Saved  time.Time  `json:"saved"`
	Data   vault.Data `json:"data"`
}

type envelope struct {
	Format  string     `json:"format"`
	Version int        `json:"version"`
	KDF     secure.KDF `json:"kdf"`
	Sealed  []byte     `json:"sealed"`
}

type Key struct {
	KDF    secure.KDF
	Secret []byte
}

func NewKey(password string) (Key, error) {
	kdf := secure.NewKDF(kdfTime, kdfMemory)
	secret, err := kdf.Key(password)

	if err != nil {
		return Key{}, fmt.Errorf("cloudsync: derive key: %w", err)
	}

	return Key{KDF: kdf, Secret: secret}, nil
}

func KeyFor(raw []byte, password string) (Key, error) {
	env, err := decodeEnvelope(raw)

	if err != nil {
		return Key{}, err
	}

	secret, err := env.KDF.Key(password)

	if err != nil {
		return Key{}, fmt.Errorf("cloudsync: derive key: %w", err)
	}

	key := Key{KDF: env.KDF, Secret: secret}

	if _, err := open(env, key); err != nil {
		return Key{}, err
	}

	return key, nil
}

func KeyOf(state vault.SyncState) Key {
	return Key{KDF: state.KDF, Secret: state.Secret}
}

func Seal(key Key, snap Snapshot) ([]byte, error) {
	plain, err := json.Marshal(snap)

	if err != nil {
		return nil, fmt.Errorf("cloudsync: encode: %w", err)
	}

	defer secure.Wipe(plain)
	env := envelope{Format: formatName, Version: formatVersion, KDF: key.KDF}
	sealed, err := secure.Seal(key.Secret, plain, env.aad())

	if err != nil {
		return nil, fmt.Errorf("cloudsync: seal: %w", err)
	}

	env.Sealed = sealed
	return json.Marshal(env)
}

func Unseal(raw []byte, key Key) (Snapshot, error) {
	env, err := decodeEnvelope(raw)

	if err != nil {
		return Snapshot{}, err
	}

	return open(env, key)
}

func (envelope envelope) aad() []byte {
	return fmt.Appendf(nil, "%s/%d/%s/%x/%d/%d/%d", envelope.Format, envelope.Version, envelope.KDF.Alg, envelope.KDF.Salt, envelope.KDF.Time, envelope.KDF.Memory, envelope.KDF.Threads)
}

func decodeEnvelope(raw []byte) (envelope, error) {
	var env envelope

	if err := json.Unmarshal(raw, &env); err != nil || env.Format != formatName {
		return envelope{}, ErrNotSyncFile
	}

	if env.Version > formatVersion {
		return envelope{}, ErrNewerVersion
	}

	return env, nil
}

func open(env envelope, key Key) (Snapshot, error) {
	plain, err := secure.Open(key.Secret, env.Sealed, env.aad())

	if err != nil {
		return Snapshot{}, err
	}

	defer secure.Wipe(plain)
	var snap Snapshot

	if err := json.Unmarshal(plain, &snap); err != nil {
		return Snapshot{}, fmt.Errorf("cloudsync: decode: %w", err)
	}

	return snap, nil
}
