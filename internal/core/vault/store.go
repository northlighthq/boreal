package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"runtime/debug"

	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/secure"
)

const (
	fileFormat   = "windgate-vault"
	fileVersion  = 4
	legacyFormat = "boreal-vault"

	vaultKDFTime   = 3
	vaultKDFMemory = 64 * 1024
)

var (
	ErrLocked        = errors.New("vault: locked")
	ErrWrongPassword = errors.New("vault: wrong password")
	ErrNoPassword    = errors.New("vault: no master password set")
	ErrNeedUnlock    = errors.New("vault: it can't be unlocked automatically on this PC")
	ErrNewerVersion  = errors.New("vault: it was saved by a newer version of Windgate")
	ErrNoKeyring     = errors.New("vault: no system keyring is available to protect the vault")
	ErrNeedPassword  = errors.New("vault: set a master password before saving")

	dataAAD       = []byte("windgate-vault-v3")
	keyAAD        = []byte("windgate-vault-key-v3")
	legacyDataAAD = []byte("boreal-vault-v3")
	legacyKeyAAD  = []byte("boreal-vault-key-v3")
)

type envelope struct {
	Format   string   `json:"format"`
	Version  int      `json:"version"`
	OS       []byte   `json:"os,omitempty"`
	Password *wrapped `json:"password,omitempty"`
	Data     []byte   `json:"data,omitempty"`
}

type wrapped struct {
	KDF     secure.KDF `json:"kdf"`
	Key     []byte     `json:"key"`
	Version int        `json:"version,omitempty"`
}

func (envelope envelope) dataAAD() []byte {
	if envelope.Format == legacyFormat {
		return legacyDataAAD
	}

	return dataAAD
}

func (wrapped *wrapped) aads() [][]byte {
	if wrapped.Version < fileVersion {
		return [][]byte{legacyKeyAAD, keyAAD}
	}

	return [][]byte{keyAAD}
}

func openWrapped(kek []byte, wrapped *wrapped) ([]byte, error) {
	var err error

	for _, aad := range wrapped.aads() {
		var key []byte

		if key, err = secure.Open(kek, wrapped.Key, aad); err == nil {
			return key, nil
		}
	}

	return nil, err
}

func OpenAt(path string) (*Vault, error) {
	vault := &Vault{path: path, data: Data{Version: version}}
	raw, err := os.ReadFile(path)

	if errors.Is(err, fs.ErrNotExist) {
		return vault, vault.create()
	}

	if err != nil {
		return nil, err
	}

	var env envelope

	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) || json.Unmarshal(raw, &env) != nil || (env.Format != fileFormat && env.Format != legacyFormat) {
		return vault, vault.migrate(raw)
	}

	if env.Format == fileFormat && env.Version > fileVersion {
		return nil, ErrNewerVersion
	}

	vault.env = env

	if env.OS == nil {
		vault.locked = true
		return vault, nil
	}

	key, err := unprotect(env.OS)

	if err != nil {
		if env.Password == nil {
			return nil, ErrNeedUnlock
		}

		vault.locked = true
		return vault, nil
	}

	if err := vault.unlockWith(key); err != nil {
		return nil, err
	}

	vault.reprotect()
	return vault, nil
}

func (vault *Vault) create() error {
	vault.key = secure.NewKey()
	vault.env = envelope{Format: fileFormat, Version: fileVersion}

	if osKey, err := protect(vault.key); err == nil {
		vault.env.OS = osKey
	}

	return nil
}

func (vault *Vault) reprotect() {
	if vault.env.Password != nil || !plainOS(vault.env.OS) {
		return
	}

	osKey, err := protect(vault.key)

	if err != nil {
		return
	}

	prev := vault.env.OS
	vault.env.OS = osKey

	if vault.save() != nil {
		forget(osKey)
		vault.env.OS = prev
	}
}

func (vault *Vault) exposed() bool {
	return vault.env.Password == nil && (vault.env.OS == nil || plainOS(vault.env.OS))
}

func (vault *Vault) NeedsPassword() bool {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	return !vault.locked && vault.exposed()
}

func (vault *Vault) migrate(old []byte) error {
	plain, err := unprotect(old)

	if err != nil {
		return err
	}

	if err := json.Unmarshal(plain, &vault.data); err != nil {
		return err
	}

	secure.Wipe(plain)

	if err := vault.create(); err != nil {
		return err
	}

	if err := vault.save(); err != nil && !errors.Is(err, ErrNeedPassword) {
		return err
	}

	return nil
}

func (vault *Vault) unlockWith(key []byte) error {
	var data Data

	if len(vault.env.Data) > 0 {
		plain, err := secure.Open(key, vault.env.Data, vault.env.dataAAD())

		if err != nil {
			return err
		}

		err = json.Unmarshal(plain, &data)
		secure.Wipe(plain)

		if err != nil {
			return err
		}
	}

	if data.Version == 0 {
		data.Version = version
	}

	vault.key, vault.data, vault.locked = key, data, false
	vault.rev++
	vault.upgrade()
	return nil
}

func (vault *Vault) upgrade() {
	if vault.env.Format != legacyFormat {
		return
	}

	prev := vault.env
	vault.env.Format, vault.env.Version = fileFormat, fileVersion

	if prev.OS != nil {
		osKey, err := protect(vault.key)

		if err != nil {
			vault.env = prev
			return
		}

		vault.env.OS = osKey
	}

	if err := vault.save(); err != nil {
		if prev.OS != nil {
			forget(vault.env.OS)
		}

		vault.env = prev
		return
	}

	if prev.OS != nil {
		forget(prev.OS)
	}
}

func (vault *Vault) save() error {
	if vault.locked {
		return ErrLocked
	}

	if vault.env.OS == nil && vault.env.Password == nil {
		return ErrNeedPassword
	}

	plain, err := json.Marshal(vault.data)

	if err != nil {
		return err
	}

	sealed, err := secure.Seal(vault.key, plain, vault.env.dataAAD())
	secure.Wipe(plain)

	if err != nil {
		return err
	}

	vault.env.Data = sealed
	raw, err := json.Marshal(vault.env)

	if err != nil {
		return err
	}

	return config.WriteAtomic(vault.path, raw)
}

func (vault *Vault) Locked() bool {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	return vault.locked
}

func (vault *Vault) HasPassword() bool {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	return vault.env.Password != nil
}

func (vault *Vault) OSUnlock() bool {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	return vault.env.OS != nil
}

func (vault *Vault) Unlock(password string) error {
	vault.mu.Lock()
	defer vault.mu.Unlock()

	if !vault.locked {
		return nil
	}

	if vault.env.Password == nil {
		return ErrNoPassword
	}

	legacy := vault.env.Password.Version < fileVersion
	key, err := vault.passwordKey(password)

	if err != nil {
		return err
	}

	if err := vault.unlockWith(key); err != nil {
		return err
	}

	if !legacy {
		return nil
	}

	return vault.save()
}

func (vault *Vault) UnlockOS() error {
	vault.mu.Lock()
	defer vault.mu.Unlock()

	if !vault.locked {
		return nil
	}

	if vault.env.OS == nil {
		return ErrNeedUnlock
	}

	key, err := unprotect(vault.env.OS)

	if err != nil {
		return ErrNeedUnlock
	}

	return vault.unlockWith(key)
}

func (vault *Vault) passwordKey(password string) ([]byte, error) {
	kek, err := vault.env.Password.KDF.Key(password)

	if err != nil {
		return nil, err
	}

	defer secure.Wipe(kek)

	wrapping := vault.env.Password
	key, err := openWrapped(kek, wrapping)

	if err != nil {
		return nil, ErrWrongPassword
	}

	if wrapping.Version >= fileVersion {
		return key, nil
	}

	sealed, err := secure.Seal(kek, key, keyAAD)

	if err != nil {
		return key, nil
	}

	vault.env.Password = &wrapped{KDF: wrapping.KDF, Key: sealed, Version: fileVersion}
	return key, nil
}

func (vault *Vault) Lock() error {
	vault.mu.Lock()
	defer vault.mu.Unlock()

	if vault.env.Password == nil && vault.env.OS == nil {
		return ErrNoPassword
	}

	if vault.locked {
		return nil
	}

	secure.Wipe(vault.key)
	vault.key, vault.data, vault.locked = nil, Data{Version: version}, true
	vault.rev++
	go debug.FreeOSMemory()
	return nil
}

func (vault *Vault) SetPassword(current, next string) error {
	vault.mu.Lock()
	defer vault.mu.Unlock()

	if vault.locked {
		return ErrLocked
	}

	if vault.env.Password != nil {
		key, err := vault.passwordKey(current)

		if err != nil {
			return err
		}

		secure.Wipe(key)
	}

	keepOS := vault.env.OS != nil && !plainOS(vault.env.OS)

	if next == "" {
		return vault.rekey(true, "")
	}

	return vault.rekey(keepOS, next)
}

func (vault *Vault) SetOSUnlock(on bool) error {
	vault.mu.Lock()
	defer vault.mu.Unlock()

	if vault.locked {
		return ErrLocked
	}

	if !on && vault.env.Password == nil {
		return ErrNoPassword
	}

	if on == (vault.env.OS != nil && !plainOS(vault.env.OS)) {
		return nil
	}

	if on {
		osKey, err := protect(vault.key)

		if err != nil {
			return err
		}

		old := vault.env.OS
		vault.env.OS = osKey
		vault.rev++

		if err := vault.save(); err != nil {
			forget(osKey)
			vault.env.OS = old
			return err
		}

		forget(old)
		return nil
	}

	old := vault.env.OS
	vault.env.OS = nil
	vault.rev++

	if err := vault.save(); err != nil {
		vault.env.OS = old
		return err
	}

	forget(old)
	return nil
}

func (vault *Vault) rekey(withOS bool, password string) error {
	prevEnv, prevKey := vault.env, vault.key
	key := secure.NewKey()
	var wrapping *wrapped

	if password != "" {
		kdf := secure.NewKDF(vaultKDFTime, vaultKDFMemory)
		kek, err := kdf.Key(password)

		if err != nil {
			return err
		}

		sealed, err := secure.Seal(kek, key, keyAAD)
		secure.Wipe(kek)

		if err != nil {
			return err
		}

		wrapping = &wrapped{KDF: kdf, Key: sealed, Version: fileVersion}
	}

	return vault.commit(prevEnv, prevKey, key, withOS, wrapping)
}

func (vault *Vault) commit(prevEnv envelope, prevKey, key []byte, withOS bool, wrapped *wrapped) error {
	next := envelope{Format: fileFormat, Version: fileVersion, Password: wrapped}

	if withOS {
		osKey, err := protect(key)

		if err != nil {
			return err
		}

		next.OS = osKey
	}

	if next.OS == nil && next.Password == nil {
		return ErrNoKeyring
	}

	vault.env, vault.key = next, key
	vault.rev++

	if err := vault.save(); err != nil {
		if next.OS != nil {
			forget(next.OS)
		}

		vault.env, vault.key = prevEnv, prevKey
		return err
	}

	if prevEnv.OS != nil {
		forget(prevEnv.OS)
	}

	secure.Wipe(prevKey)
	return nil
}

const MinPassword = 10

var (
	ErrShortPassword = errors.New("use at least 10 characters for the master password")
	ErrMismatch      = errors.New("the two passwords don't match")
)

func CheckPassword(password, repeat string) error {
	if len([]rune(password)) < MinPassword {
		return ErrShortPassword
	}

	if password != repeat {
		return ErrMismatch
	}

	return nil
}
