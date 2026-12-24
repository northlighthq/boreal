package accountsync

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/northlighthq/windgate/internal/core/cloudsync"
	"github.com/northlighthq/windgate/internal/core/google"
	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	checkInterval  = 10 * time.Second
	changeDebounce = 5 * time.Second
	pullInterval   = 5 * time.Minute
	runTimeout     = 90 * time.Second
	unknownDevice  = "another computer"
)

var ErrNotReady = errors.New("accountsync: sign in and set an encryption key first")

type Status struct {
	Running   bool
	Err       error
	Conflicts []cloudsync.Conflict
}

type Syncer struct {
	vault    *vault.Vault
	onChange func()
	newStore func(ctx context.Context, refresh string) cloudsync.Store
	kick     chan struct{}
	run      sync.Mutex
	mu       sync.Mutex
	status   Status
	syncedAt uint64
	changed  time.Time
	seenRev  uint64
	pulled   time.Time
	locked   bool
	pictured bool
}

func New(store *vault.Vault, onChange func()) *Syncer {
	return &Syncer{vault: store, onChange: onChange, newStore: driveStore, kick: make(chan struct{}, 1)}
}

func DeviceName() string {
	name, err := os.Hostname()

	if err != nil || name == "" {
		return unknownDevice
	}

	return name
}

func (syncer *Syncer) Status() Status {
	syncer.mu.Lock()
	defer syncer.mu.Unlock()

	return syncer.status
}

func (syncer *Syncer) Kick() {
	select {
	case syncer.kick <- struct{}{}:
	default:
	}
}

func (syncer *Syncer) Start(ctx context.Context) {
	go syncer.loop(ctx)
	syncer.Kick()
}

func (syncer *Syncer) loop(ctx context.Context) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-syncer.kick:
			syncer.runIfReady(ctx)
		case <-ticker.C:
			if syncer.due() {
				syncer.runIfReady(ctx)
			}
		}
	}
}

func (syncer *Syncer) due() bool {
	wasLocked := syncer.locked
	syncer.locked = syncer.vault.Locked()

	if wasLocked && !syncer.locked {
		return true
	}

	revision := syncer.vault.Revision()

	if revision != syncer.seenRev {
		syncer.seenRev, syncer.changed = revision, time.Now()
	}

	syncer.mu.Lock()
	defer syncer.mu.Unlock()

	pending := revision != syncer.syncedAt && time.Since(syncer.changed) >= changeDebounce
	return pending || time.Since(syncer.pulled) >= pullInterval
}

func (syncer *Syncer) runIfReady(ctx context.Context) {
	if syncer.vault.Locked() {
		return
	}

	syncer.refreshPicture(ctx)

	if !syncer.vault.Sync().Ready() {
		return
	}

	syncer.Now(ctx)
}

func (syncer *Syncer) Now(ctx context.Context) (cloudsync.Result, error) {
	return syncer.Resolve(ctx, nil)
}

func (syncer *Syncer) Resolve(ctx context.Context, choices cloudsync.Choices) (cloudsync.Result, error) {
	syncer.run.Lock()
	defer syncer.run.Unlock()

	syncer.setStatus(func(status *Status) { status.Running = true })
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()

	result, err := syncer.once(ctx, choices)

	retry := errors.Is(err, vault.ErrChangedDuringSync)

	if retry {
		err = nil
	}

	revision := syncer.vault.Revision()

	syncer.setStatus(func(status *Status) {
		status.Running, status.Err = false, err
		syncer.pulled = time.Now()

		if err == nil && !retry {
			syncer.syncedAt = revision
		}

		if err == nil {
			status.Conflicts = result.Conflicts
		}
	})

	return result, err
}

func (syncer *Syncer) once(ctx context.Context, choices cloudsync.Choices) (cloudsync.Result, error) {
	state := syncer.vault.Sync()

	if !state.Ready() {
		return cloudsync.Result{}, ErrNotReady
	}

	store := syncer.newStore(ctx, state.Account.Refresh)
	revision := syncer.vault.Revision()
	result, err := cloudsync.Run(ctx, store, cloudsync.KeyOf(state), DeviceName(), syncer.vault.Snapshot(), state, choices)

	if err != nil {
		return cloudsync.Result{}, err
	}

	if len(result.Conflicts) == 0 {
		merged := result.Merged
		state.Base, state.LastSync = &merged, time.Now()
	}

	return result, syncer.vault.ApplySynced(result.Merged, state, revision)
}

func (syncer *Syncer) Reset() {
	syncer.setStatus(func(status *Status) { *status = Status{} })
}

func (syncer *Syncer) setStatus(change func(*Status)) {
	syncer.mu.Lock()
	change(&syncer.status)
	syncer.mu.Unlock()

	if syncer.onChange != nil {
		syncer.onChange()
	}
}

func driveStore(ctx context.Context, refresh string) cloudsync.Store {
	return google.NewDrive(ctx, refresh)
}

func (syncer *Syncer) refreshPicture(ctx context.Context) {
	state := syncer.vault.Sync()

	if syncer.pictured || !state.SignedIn() || len(state.Account.Picture) > 0 {
		return
	}

	syncer.pictured = true
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	account, err := google.FetchAccount(ctx, state.Account.Refresh)

	if err != nil || len(account.Picture) == 0 {
		return
	}

	current := syncer.vault.Sync()

	if !current.SignedIn() || current.Account.Refresh != account.Refresh {
		return
	}

	current.Account = &account

	if err := syncer.vault.SetSync(current); err == nil && syncer.onChange != nil {
		syncer.onChange()
	}
}
