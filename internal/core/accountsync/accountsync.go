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

func New(v *vault.Vault, onChange func()) *Syncer {
	return &Syncer{vault: v, onChange: onChange, newStore: driveStore, kick: make(chan struct{}, 1)}
}

func DeviceName() string {
	name, err := os.Hostname()

	if err != nil || name == "" {
		return unknownDevice
	}

	return name
}

func (s *Syncer) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.status
}

func (s *Syncer) Kick() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

func (s *Syncer) Start(ctx context.Context) {
	go s.loop(ctx)
	s.Kick()
}

func (s *Syncer) loop(ctx context.Context) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.kick:
			s.runIfReady(ctx)
		case <-ticker.C:
			if s.due() {
				s.runIfReady(ctx)
			}
		}
	}
}

func (s *Syncer) due() bool {
	wasLocked := s.locked
	s.locked = s.vault.Locked()

	if wasLocked && !s.locked {
		return true
	}

	revision := s.vault.Revision()

	if revision != s.seenRev {
		s.seenRev, s.changed = revision, time.Now()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	pending := revision != s.syncedAt && time.Since(s.changed) >= changeDebounce
	return pending || time.Since(s.pulled) >= pullInterval
}

func (s *Syncer) runIfReady(ctx context.Context) {
	if s.vault.Locked() {
		return
	}

	s.refreshPicture(ctx)

	if !s.vault.Sync().Ready() {
		return
	}

	s.Now(ctx)
}

func (s *Syncer) Now(ctx context.Context) (cloudsync.Result, error) {
	return s.Resolve(ctx, nil)
}

func (s *Syncer) Resolve(ctx context.Context, choices cloudsync.Choices) (cloudsync.Result, error) {
	s.run.Lock()
	defer s.run.Unlock()

	s.setStatus(func(status *Status) { status.Running = true })
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()

	result, err := s.once(ctx, choices)

	retry := errors.Is(err, vault.ErrChangedDuringSync)

	if retry {
		err = nil
	}

	revision := s.vault.Revision()

	s.setStatus(func(status *Status) {
		status.Running, status.Err = false, err
		s.pulled = time.Now()

		if err == nil && !retry {
			s.syncedAt = revision
		}

		if err == nil {
			status.Conflicts = result.Conflicts
		}
	})

	return result, err
}

func (s *Syncer) once(ctx context.Context, choices cloudsync.Choices) (cloudsync.Result, error) {
	state := s.vault.Sync()

	if !state.Ready() {
		return cloudsync.Result{}, ErrNotReady
	}

	store := s.newStore(ctx, state.Account.Refresh)
	revision := s.vault.Revision()
	result, err := cloudsync.Run(ctx, store, cloudsync.KeyOf(state), DeviceName(), s.vault.Snapshot(), state, choices)

	if err != nil {
		return cloudsync.Result{}, err
	}

	if len(result.Conflicts) == 0 {
		merged := result.Merged
		state.Base, state.LastSync = &merged, time.Now()
	}

	return result, s.vault.ApplySynced(result.Merged, state, revision)
}

func (s *Syncer) Reset() {
	s.setStatus(func(status *Status) { *status = Status{} })
}

func (s *Syncer) setStatus(change func(*Status)) {
	s.mu.Lock()
	change(&s.status)
	s.mu.Unlock()

	if s.onChange != nil {
		s.onChange()
	}
}

func driveStore(ctx context.Context, refresh string) cloudsync.Store {
	return google.NewDrive(ctx, refresh)
}

func (s *Syncer) refreshPicture(ctx context.Context) {
	state := s.vault.Sync()

	if s.pictured || !state.SignedIn() || len(state.Account.Picture) > 0 {
		return
	}

	s.pictured = true
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	account, err := google.FetchAccount(ctx, state.Account.Refresh)

	if err != nil || len(account.Picture) == 0 {
		return
	}

	current := s.vault.Sync()

	if !current.SignedIn() || current.Account.Refresh != account.Refresh {
		return
	}

	current.Account = &account

	if err := s.vault.SetSync(current); err == nil && s.onChange != nil {
		s.onChange()
	}
}
