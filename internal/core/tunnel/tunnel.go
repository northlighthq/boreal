package tunnel

import (
	"context"
	"sync"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
)

type State struct {
	Starting bool
	Shared   bool
	Tunnel   *sshx.Tunnel
	Client   *sshx.Client
	Err      error
}

type DialFunc func(ctx context.Context, forward vault.Forward) (*sshx.Client, error)

type Notify func(title, message string)

type Manager struct {
	mu      sync.Mutex
	states  map[string]*State
	dropped map[string]vault.Forward

	dial    DialFunc
	changed func()
	info    Notify
	success Notify
	fail    Notify
}

func New(dial DialFunc) *Manager {
	noop := func(string, string) {}

	return &Manager{
		states:  map[string]*State{},
		dropped: map[string]vault.Forward{},
		dial:    dial,
		changed: func() {},
		info:    noop,
		success: noop,
		fail:    noop,
	}
}

func (manager *Manager) OnChange(fn func()) {
	if fn != nil {
		manager.changed = fn
	}
}

func (manager *Manager) OnNotify(info, success, fail Notify) {
	if info != nil {
		manager.info = info
	}

	if success != nil {
		manager.success = success
	}

	if fail != nil {
		manager.fail = fail
	}
}

func (manager *Manager) State(id string) (State, bool) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	state, ok := manager.states[id]

	if !ok {
		return State{}, false
	}

	return *state, true
}

func (manager *Manager) Active() int {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	count := 0

	for _, state := range manager.states {
		if state.Tunnel != nil {
			count++
		}
	}

	return count
}

func (manager *Manager) Start(forward vault.Forward) {
	if st, ok := manager.claim(forward.ID); ok {
		go manager.open(forward, nil, st)
	}
}

func (manager *Manager) StartOn(forward vault.Forward, client *sshx.Client) {
	if st, ok := manager.claim(forward.ID); ok {
		go manager.open(forward, client, st)
	}
}

func (manager *Manager) claim(id string) (*State, bool) {
	manager.mu.Lock()

	if state, ok := manager.states[id]; ok && (state.Starting || state.Tunnel != nil) {
		manager.mu.Unlock()
		return nil, false
	}

	st := &State{Starting: true}
	manager.states[id] = st
	manager.mu.Unlock()
	manager.changed()
	return st, true
}

func (manager *Manager) open(forward vault.Forward, shared *sshx.Client, claimed *State) {
	client, err := shared, error(nil)

	if client == nil {
		client, err = manager.dial(context.Background(), forward)
	}

	var tun *sshx.Tunnel

	if err == nil {
		tun, err = sshx.StartForward(client, forward)

		if err != nil && shared == nil {
			client.Close()
		}
	}

	manager.mu.Lock()

	if manager.states[forward.ID] != claimed {
		manager.mu.Unlock()

		if tun != nil {
			tun.Close()
		}

		if client != nil && shared == nil {
			client.Close()
		}

		return
	}

	manager.states[forward.ID] = &State{Tunnel: tun, Client: client, Shared: shared != nil, Err: err}
	manager.mu.Unlock()

	if err != nil {
		manager.fail("Couldn't open tunnel "+Label(forward), err.Error())
		manager.changed()
		return
	}

	if shared == nil {
		manager.success("Tunnel active", sshx.Describe(forward))
	}

	go manager.watch(forward.ID, tun, client, shared != nil)
	manager.changed()
}

func (manager *Manager) watch(id string, tun *sshx.Tunnel, client *sshx.Client, shared bool) {
	done := make(chan struct{})

	go func() {
		client.Wait()
		close(done)
	}()

	select {
	case <-tun.Done():
	case <-done:
	}

	manager.mu.Lock()
	state, ok := manager.states[id]

	if !ok || state.Tunnel != tun {
		manager.mu.Unlock()
		return
	}

	delete(manager.states, id)
	manager.mu.Unlock()
	tun.Close()

	if !shared {
		client.Close()
		manager.mu.Lock()
		manager.dropped[id] = tun.Rule
		manager.mu.Unlock()
		manager.info("Tunnel stopped", sshx.Describe(tun.Rule))
	}

	manager.changed()
}

func (manager *Manager) Stop(id string) {
	manager.mu.Lock()
	state, ok := manager.states[id]
	delete(manager.states, id)
	delete(manager.dropped, id)
	manager.mu.Unlock()

	if !ok {
		return
	}

	if state.Tunnel != nil {
		state.Tunnel.Close()
	}

	if state.Client != nil && !state.Shared {
		state.Client.Close()
	}

	manager.changed()
}

func (manager *Manager) TakeDropped(hostID string) []string {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	var ids []string

	for id, forward := range manager.dropped {
		if forward.HostID == hostID {
			ids = append(ids, id)
			delete(manager.dropped, id)
		}
	}

	return ids
}

func (manager *Manager) Running() []string {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	ids := make([]string, 0, len(manager.states))

	for id, state := range manager.states {
		if (state.Tunnel != nil || state.Starting) && !state.Shared {
			ids = append(ids, id)
		}
	}

	return ids
}

func (manager *Manager) Traffic(hostID string) (int, sshx.Traffic) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	var sum sshx.Traffic
	count := 0

	for _, state := range manager.states {
		if state.Tunnel == nil || (hostID != "" && state.Tunnel.Rule.HostID != hostID) {
			continue
		}

		count++
		sum.Add(state.Tunnel.Traffic())
	}

	return count, sum
}

func (manager *Manager) StopAll() {
	manager.mu.Lock()
	ids := make([]string, 0, len(manager.states))

	for id := range manager.states {
		ids = append(ids, id)
	}

	manager.mu.Unlock()

	for _, id := range ids {
		manager.Stop(id)
	}
}

func Label(forward vault.Forward) string {
	if forward.Label != "" {
		return forward.Label
	}

	return sshx.Describe(forward)
}
