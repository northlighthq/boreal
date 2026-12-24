package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	defaultPort     = 22
	maxPort         = 65535
	asideLayout     = "20060102-150405"
	defaultKeyLabel = "iPhone key"
	importedLabel   = "Imported key"
)

var (
	errAddress      = errors.New("enter the server's address or name")
	errPort         = errors.New("use a port between 1 and 65535")
	errUsername     = errors.New("usernames can't contain spaces")
	errKey          = errors.New("choose the key this host signs in with")
	errCommand      = errors.New("enter the command to run")
	errImport       = errors.New("this doesn't look like a private key, or the passphrase is wrong")
	errUnlock       = errors.New("that password isn't right")
	errCurrent      = errors.New("the current password isn't right")
	errNotResetable = errors.New("only a vault this iPhone can't open can be set aside")
)

type identified struct {
	ID string `json:"id"`
}

func (bridge *Bridge) openVault() error {
	store, err := vault.Open()

	bridge.mu.Lock()
	bridge.vault, bridge.openErr = store, err
	bridge.mu.Unlock()

	bridge.changed()
	return err
}

func (bridge *Bridge) retryVault(json.RawMessage) (any, error) {
	if _, err := bridge.store(); err == nil {
		return nil, nil
	}

	return nil, bridge.openVault()
}

func (bridge *Bridge) resetVault(json.RawMessage) (any, error) {
	bridge.mu.Lock()
	openErr := bridge.openErr
	bridge.mu.Unlock()

	if !errors.Is(openErr, vault.ErrNeedUnlock) {
		return nil, errNotResetable
	}

	dir, err := config.Dir()

	if err != nil {
		return nil, fmt.Errorf("bridge: reset: %w", err)
	}

	path := filepath.Join(dir, vault.FileName)

	if err := os.Rename(path, path+".unreadable-"+time.Now().Format(asideLayout)); err != nil {
		return nil, fmt.Errorf("bridge: reset: %w", err)
	}

	return nil, bridge.openVault()
}

func (bridge *Bridge) unlock(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		Password string `json:"password"`
	}](input)

	if err != nil {
		return nil, err
	}

	store, err := bridge.store()

	if err != nil {
		return nil, err
	}

	err = store.Unlock(params.Password)

	if errors.Is(err, vault.ErrWrongPassword) {
		return nil, errUnlock
	}

	if err != nil {
		return nil, err
	}

	bridge.changed()
	return nil, nil
}

func (bridge *Bridge) lock(json.RawMessage) (any, error) {
	store, err := bridge.store()

	if err != nil {
		return nil, err
	}

	if err := store.Lock(); err != nil {
		return nil, err
	}

	bridge.changed()
	return nil, nil
}

func (bridge *Bridge) setPassword(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		Current string `json:"current"`
		Next    string `json:"next"`
		Repeat  string `json:"repeat"`
	}](input)

	if err != nil {
		return nil, err
	}

	store, err := bridge.store()

	if err != nil {
		return nil, err
	}

	if params.Next != "" || params.Repeat != "" {
		if err := vault.CheckPassword(params.Next, params.Repeat); err != nil {
			return nil, err
		}
	}

	err = store.SetPassword(params.Current, params.Next)

	if errors.Is(err, vault.ErrWrongPassword) {
		return nil, errCurrent
	}

	if err != nil {
		return nil, err
	}

	if params.Next != "" {
		err = store.SetOSUnlock(false)
	}

	bridge.changed()
	return nil, err
}

func (bridge *Bridge) saveHost(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		HostView
		Password *string `json:"password"`
	}](input)

	if err != nil {
		return nil, err
	}

	store, err := bridge.store()

	if err != nil {
		return nil, err
	}

	host, _ := store.Host(params.ID)
	host.Label = strings.TrimSpace(params.Label)
	host.Address = strings.TrimSpace(params.Address)
	host.Username = strings.TrimSpace(params.Username)
	host.Port = params.Port
	host.Auth = params.Auth
	host.KeyID = params.KeyID
	host.JumpID = params.JumpID
	host.Group = strings.TrimSpace(params.Folder)
	host.StartupCommand = strings.TrimSpace(params.StartupCommand)

	if host.Port == 0 {
		host.Port = defaultPort
	}

	if params.Password != nil {
		host.Password = *params.Password
	}

	if host.Auth == vault.AuthKey {
		host.Password = ""
	}

	if err := checkHost(store, host); err != nil {
		return nil, err
	}

	saved, err := store.SaveHost(host)

	if err != nil {
		return nil, err
	}

	bridge.refreshHosts()
	return identified{ID: saved.ID}, nil
}

func checkHost(store *vault.Vault, host vault.Host) error {
	if host.Address == "" || strings.ContainsFunc(host.Address, unicode.IsSpace) {
		return errAddress
	}

	if host.Port < 1 || host.Port > maxPort {
		return errPort
	}

	if strings.ContainsFunc(host.Username, unicode.IsSpace) {
		return errUsername
	}

	if host.Auth != vault.AuthKey {
		return nil
	}

	if _, ok := store.Key(host.KeyID); !ok {
		return errKey
	}

	return nil
}

func (bridge *Bridge) deleteHost(input json.RawMessage) (any, error) {
	if err := bridge.remove(input, (*vault.Vault).DeleteHost); err != nil {
		return nil, err
	}

	bridge.refreshHosts()
	return nil, nil
}

func (bridge *Bridge) deleteKey(input json.RawMessage) (any, error) {
	return nil, bridge.remove(input, (*vault.Vault).DeleteKey)
}

func (bridge *Bridge) deleteSnippet(input json.RawMessage) (any, error) {
	return nil, bridge.remove(input, (*vault.Vault).DeleteSnippet)
}

func (bridge *Bridge) remove(input json.RawMessage, drop func(*vault.Vault, string) error) error {
	params, err := decode[identified](input)

	if err != nil {
		return err
	}

	store, err := bridge.store()

	if err != nil {
		return err
	}

	if err := drop(store, params.ID); err != nil {
		return err
	}

	bridge.changed()
	return nil
}

func (bridge *Bridge) generateKey(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		Label      string `json:"label"`
		Passphrase string `json:"passphrase"`
	}](input)

	if err != nil {
		return nil, err
	}

	key, err := sshx.GenerateKey(sshx.KeyEd25519, 0, labelOr(params.Label, defaultKeyLabel), params.Passphrase)

	if err != nil {
		return nil, err
	}

	return bridge.keep(key)
}

func (bridge *Bridge) importKey(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		Label      string `json:"label"`
		Private    string `json:"private"`
		Passphrase string `json:"passphrase"`
	}](input)

	if err != nil {
		return nil, err
	}

	key, err := sshx.ImportKey(labelOr(params.Label, importedLabel), []byte(strings.TrimSpace(params.Private)), params.Passphrase)

	if err != nil {
		return nil, errImport
	}

	return bridge.keep(key)
}

func (bridge *Bridge) keep(key vault.Key) (any, error) {
	store, err := bridge.store()

	if err != nil {
		return nil, err
	}

	saved, err := store.SaveKey(key)

	if err != nil {
		return nil, err
	}

	bridge.changed()
	return identified{ID: saved.ID}, nil
}

func (bridge *Bridge) saveSnippet(input json.RawMessage) (any, error) {
	params, err := decode[SnippetView](input)

	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(params.Command) == "" {
		return nil, errCommand
	}

	store, err := bridge.store()

	if err != nil {
		return nil, err
	}

	snippet := findSnippet(store, params.ID)
	snippet.Label = strings.TrimSpace(params.Label)
	snippet.Command = strings.TrimRight(params.Command, " \r\n")

	saved, err := store.SaveSnippet(snippet)

	if err != nil {
		return nil, err
	}

	bridge.changed()
	return identified{ID: saved.ID}, nil
}

func findSnippet(store *vault.Vault, id string) vault.Snippet {
	for _, snippet := range store.Snapshot().Snippets {
		if snippet.ID == id {
			return snippet
		}
	}

	return vault.Snippet{}
}

func labelOr(label, fallback string) string {
	if label = strings.TrimSpace(label); label != "" {
		return label
	}

	return fallback
}
