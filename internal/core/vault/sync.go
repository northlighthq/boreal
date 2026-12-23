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

func (s SyncState) SignedIn() bool {
	return s.Account != nil && s.Account.Refresh != ""
}

func (s SyncState) Ready() bool {
	return s.SignedIn() && len(s.Secret) > 0
}

func (v *Vault) Sync() SyncState {
	v.mu.RLock()
	defer v.mu.RUnlock()

	state := v.data.Sync
	state.Secret = slices.Clone(state.Secret)

	if state.Account != nil {
		account := *state.Account
		state.Account = &account
	}

	return state
}

func (v *Vault) SyncAccount() (Account, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()

	if v.data.Sync.Account == nil {
		return Account{}, false
	}

	return *v.data.Sync.Account, true
}

func (v *Vault) SetSync(state SyncState) error {
	return v.update(func(d *Data) {
		d.Sync = state
	})
}

var ErrChangedDuringSync = errors.New("vault: changed while syncing")

func (v *Vault) ApplySynced(merged Data, state SyncState, revision uint64) error {
	v.mu.RLock()
	changed := v.rev != revision
	v.mu.RUnlock()

	if changed {
		return ErrChangedDuringSync
	}

	return v.update(func(d *Data) {
		d.Hosts = merged.Hosts
		d.Keys = merged.Keys
		d.Forwards = merged.Forwards
		d.Snippets = merged.Snippets
		d.Triggers = merged.Triggers
		d.KnownHosts = merged.KnownHosts
		d.Folders = merged.Folders
		d.Sync = state
	})
}
