package mcp

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
)

var withTunnels = vault.MCPPolicy{Enabled: true, Read: true, Tunnels: true, Folders: []string{"Production"}}

type fakeTunnel struct {
	done chan struct{}
	once sync.Once
}

func (tunnel *fakeTunnel) Close() error {
	tunnel.once.Do(func() { close(tunnel.done) })
	return nil
}

func (tunnel *fakeTunnel) Done() <-chan struct{} { return tunnel.done }
func (tunnel *fakeTunnel) Traffic() sshx.Traffic { return sshx.Traffic{Conns: 2} }

func (tunnel *fakeTunnel) closed() bool {
	select {
	case <-tunnel.done:
		return true
	default:
		return false
	}
}

func (view *fakeView) Forward(_ context.Context, host vault.Host, forward vault.Forward) (Tunnel, error) {
	view.mu.Lock()
	defer view.mu.Unlock()
	tunnel := &fakeTunnel{done: make(chan struct{})}
	view.forwards = append(view.forwards, host.ID+"/"+forward.ID)
	view.open = append(view.open, tunnel)
	return tunnel, nil
}

func (view *fakeView) started() []*fakeTunnel {
	view.mu.Lock()
	defer view.mu.Unlock()
	return append([]*fakeTunnel(nil), view.open...)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)

	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}

		time.Sleep(5 * time.Millisecond)
	}
}

func TestTunnelsNeedTheirOwnSwitch(t *testing.T) {
	fixture := setup(t, vault.MCPPolicy{Enabled: true, Read: true, Access: true, Execute: true, Files: true, WriteFiles: true, AllHosts: true})

	calls := map[string]map[string]any{
		toolListTunnels: {},
		toolStartTunnel: {"tunnel": "pg"},
		toolStopTunnel:  {"tunnel": "pg"},
	}

	for tool, args := range calls {
		if text, isErr := fixture.call(t, tool, args); !isErr || !strings.Contains(text, "tunnels isn't allowed") {
			t.Fatalf("%s without Tunnels: %v %q", tool, isErr, text)
		}
	}

	if len(fixture.view.started()) != 0 {
		t.Fatal("a tunnel started without permission")
	}
}

func TestListTunnelsOnlyShowsSharedHosts(t *testing.T) {
	fixture := setup(t, withTunnels)

	text, isErr := fixture.call(t, toolListTunnels, map[string]any{})

	if isErr || !strings.Contains(text, `"id":"pg"`) || !strings.Contains(text, `"id":"lan"`) || strings.Contains(text, "dbf") {
		t.Fatalf("list = %v %q", isErr, text)
	}

	if !strings.Contains(text, `"label":"Public web","route":"0.0.0.0:8080 → localhost:80","running":false,"startable":false`) {
		t.Fatalf("an open tunnel should be marked as not startable: %q", text)
	}
}

func TestStartAndStopATunnel(t *testing.T) {
	fixture := setup(t, withTunnels)

	text, isErr := fixture.call(t, toolStartTunnel, map[string]any{"tunnel": "postgres", "minutes": 30})

	if isErr || !strings.Contains(text, `"running":true`) || !strings.Contains(text, `"until":"2026-11-20T12:30:00Z"`) {
		t.Fatalf("start = %v %q", isErr, text)
	}

	if _, isErr := fixture.call(t, toolStartTunnel, map[string]any{"tunnel": "pg"}); isErr || len(fixture.view.started()) != 1 {
		t.Fatalf("starting it again opened another tunnel: %v", fixture.view.forwards)
	}

	if text, _ := fixture.call(t, toolListTunnels, map[string]any{}); !strings.Contains(text, `"connections":2`) {
		t.Fatalf("list while running = %q", text)
	}

	if text, isErr := fixture.call(t, toolStopTunnel, map[string]any{"tunnel": "pg"}); isErr || !strings.Contains(text, `"running":false`) {
		t.Fatalf("stop = %v %q", isErr, text)
	}

	if !fixture.view.started()[0].closed() {
		t.Fatal("stopping didn't close the tunnel")
	}

	if text, isErr := fixture.call(t, toolStopTunnel, map[string]any{"tunnel": "pg"}); !isErr || !strings.Contains(text, "isn't running") {
		t.Fatalf("stop twice = %v %q", isErr, text)
	}

	last := fixture.log.records[len(fixture.log.records)-1]

	if last.Tool != toolStopTunnel || last.Tunnel != "127.0.0.1:15432 → localhost:5432" {
		t.Fatalf("record = %+v", last)
	}
}

func TestOpenAndUnsharedTunnelsDontStart(t *testing.T) {
	fixture := setup(t, withTunnels)

	if text, isErr := fixture.call(t, toolStartTunnel, map[string]any{"tunnel": "lan"}); !isErr || !strings.Contains(text, "other machines") {
		t.Fatalf("open bind = %v %q", isErr, text)
	}

	if text, isErr := fixture.call(t, toolStartTunnel, map[string]any{"tunnel": "dbf"}); !isErr || !strings.Contains(text, "no tunnel") {
		t.Fatalf("unshared host = %v %q", isErr, text)
	}

	if len(fixture.view.started()) != 0 {
		t.Fatalf("tunnels started: %v", fixture.view.forwards)
	}
}

func TestTunnelStopsAfterItsTime(t *testing.T) {
	fixture := setup(t, withTunnels)
	fixture.srv.tun.minute = 20 * time.Millisecond

	fixture.call(t, toolStartTunnel, map[string]any{"tunnel": "pg", "minutes": 1})
	eventually(t, "the tunnel didn't stop after its time", func() bool { return fixture.view.started()[0].closed() })

	if text, _ := fixture.call(t, toolListTunnels, map[string]any{}); strings.Contains(text, `"running":true`) {
		t.Fatalf("still listed as running: %q", text)
	}
}

func TestTunnelStopsWhenThePermissionIsTurnedOff(t *testing.T) {
	fixture := setup(t, withTunnels)
	fixture.srv.tun.recheck = 10 * time.Millisecond

	fixture.call(t, toolStartTunnel, map[string]any{"tunnel": "pg"})
	time.Sleep(30 * time.Millisecond)

	if fixture.view.started()[0].closed() {
		t.Fatal("the tunnel stopped while still allowed")
	}

	policy := withTunnels
	policy.Tunnels = false
	fixture.view.setPolicy(policy)
	eventually(t, "the tunnel kept running after the permission was turned off", func() bool { return fixture.view.started()[0].closed() })
}

func TestTunnelThatDiesIsForgotten(t *testing.T) {
	fixture := setup(t, withTunnels)
	fixture.call(t, toolStartTunnel, map[string]any{"tunnel": "pg"})
	fixture.view.started()[0].Close()

	eventually(t, "a dead tunnel is still listed as running", func() bool {
		text, _ := fixture.call(t, toolListTunnels, map[string]any{})
		return !strings.Contains(text, `"running":true`)
	})

	fixture.call(t, toolStartTunnel, map[string]any{"tunnel": "pg"})

	if len(fixture.view.started()) != 2 {
		t.Fatal("a dead tunnel couldn't be started again")
	}
}

func TestCloseStopsEveryTunnel(t *testing.T) {
	fixture := setup(t, withTunnels)
	fixture.call(t, toolStartTunnel, map[string]any{"tunnel": "pg"})
	fixture.srv.Close()

	if !fixture.view.started()[0].closed() {
		t.Fatal("Close left a tunnel running")
	}
}

func TestRemoteTunnelsCannotBeStarted(t *testing.T) {
	fixture := setup(t, withTunnels)

	text, isErr := fixture.call(t, toolListTunnels, map[string]any{})

	if isErr || !strings.Contains(text, `"id":"rev"`) || !strings.Contains(text, `"route":"remote 127.0.0.1:3000 → localhost:3000","running":false,"startable":false`) {
		t.Fatalf("a remote tunnel should be listed as not startable: %v %q", isErr, text)
	}

	if text, isErr := fixture.call(t, toolStartTunnel, map[string]any{"tunnel": "rev"}); !isErr || !strings.Contains(text, "listens on the server") {
		t.Fatalf("starting a remote tunnel = %v %q", isErr, text)
	}

	if len(fixture.view.started()) != 0 {
		t.Fatal("a remote tunnel was started over MCP")
	}
}
