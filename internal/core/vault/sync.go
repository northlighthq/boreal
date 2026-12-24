package vault

import (
	"errors"
	"slices"
	"time"

	"github.com/northlighthq/windgate/internal/core/secure"
)

type Account struct {
	Provider string `json:"provider"`
	Name     string `json:"name,omitempty"`
	Email    string `json:"email,omitempty"`
	Picture  []byte `json:"picture,omitempty"`
	Refresh  string `json:"refresh"`
}

type SyncState struct {
	Account  *Account   `json:"account,omitempty"`
	KDF      secure.KDF `json:"kdf,omitzero"`
	Secret   []byte     `json:"secret,omitempty"`
	Base     *Data      `json:"base,omitempty"`
	LastSync time.Time  `json:"lastSync,omitzero"`
}

func (syncState SyncState) SignedIn() bool {
	return syncState.Account != nil && syncState.Account.Refresh != ""
}

func (syncState SyncState) Ready() bool {
	return syncState.SignedIn() && len(syncState.Secret) > 0
}

func (vault *Vault) Sync() SyncState {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	state := vault.data.Sync
	state.Secret = slices.Clone(state.Secret)

	if state.Account != nil {
		account := *state.Account
		state.Account = &account
	}

	return state
}

func (vault *Vault) SyncAccount() (Account, bool) {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	if vault.data.Sync.Account == nil {
		return Account{}, false
	}

	return *vault.data.Sync.Account, true
}

func (vault *Vault) SetSync(state SyncState) error {
	return vault.update(func(data *Data) {
		data.Sync = state
	})
}

var ErrChangedDuringSync = errors.New("vault: changed while syncing")

func (vault *Vault) ApplySynced(merged Data, state SyncState, revision uint64) error {
	vault.mu.RLock()
	changed := vault.rev != revision
	vault.mu.RUnlock()

	if changed {
		return ErrChangedDuringSync
	}

	return vault.update(func(data *Data) {
		data.Hosts = merged.Hosts
		data.Keys = merged.Keys
		data.Forwards = merged.Forwards
		data.Snippets = merged.Snippets
		data.Triggers = merged.Triggers
		data.KnownHosts = merged.KnownHosts
		data.Folders = merged.Folders
		data.Sync = state
	})
}
