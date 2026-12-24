package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	toolListTunnels   = "list_tunnels"
	toolStartTunnel   = "start_tunnel"
	toolStopTunnel    = "stop_tunnel"
	defaultTunnelTime = 60
	maxTunnelTime     = 8 * 60
	tunnelRecheck     = 10 * time.Second
)

var (
	errNoTunnels   = errors.New("starting tunnels isn't allowed. It can be allowed in " + settingsPath)
	errOpenBind    = errors.New("this tunnel listens on an address other machines can reach, so it can only be started from Windgate")
	errRemoteBind  = errors.New("this tunnel listens on the server, not on this computer, so it can only be started from Windgate")
	errNotRunning  = errors.New("this tunnel isn't running in this MCP session")
	errTunnelEmpty = errors.New("give the id or label of a tunnel from list_tunnels")
)

type Tunnel interface {
	Close() error
	Done() <-chan struct{}
	Traffic() sshx.Traffic
}

type running struct {
	tunnel Tunnel
	until  time.Time
	timer  *time.Timer
}

type tunnels struct {
	mu      sync.Mutex
	running map[string]*running
	minute  time.Duration
	recheck time.Duration
	quit    chan struct{}
	once    sync.Once
	watch   bool
}

type TunnelOut struct {
	ID          string     `json:"id"`
	Label       string     `json:"label"`
	Host        string     `json:"host"`
	Kind        string     `json:"kind"`
	Route       string     `json:"route"`
	Running     bool       `json:"running"`
	Until       *time.Time `json:"until,omitempty"`
	Connections int        `json:"connections,omitempty"`
	Startable   bool       `json:"startable"`
}

type ListTunnelsOut struct {
	Tunnels []TunnelOut `json:"tunnels"`
}

type StartTunnelIn struct {
	Tunnel  string `json:"tunnel" jsonschema:"id or label of a tunnel from list_tunnels"`
	Minutes int    `json:"minutes,omitempty" jsonschema:"minutes before Windgate stops the tunnel, from 1 to 480. 60 by default"`
}

type TunnelIn struct {
	Tunnel string `json:"tunnel" jsonschema:"id or label of a tunnel from list_tunnels"`
}

func (server *Server) addTunnels(srv *mcp.Server) {
	closed, destructive := false, false
	reads := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed}
	changes := &mcp.ToolAnnotations{IdempotentHint: true, DestructiveHint: &destructive, OpenWorldHint: &closed}

	mcp.AddTool(srv, &mcp.Tool{Name: toolListTunnels, Description: "List the tunnels (port forwards) saved in Windgate for hosts shared over MCP, and which ones this MCP session is running.", Annotations: reads}, server.listTunnels)
	mcp.AddTool(srv, &mcp.Tool{Name: toolStartTunnel, Description: fmt.Sprintf("Start a tunnel saved in Windgate. It runs while this MCP session is open and stops after the given minutes (%d by default, %d at most). Only tunnels that listen on this computer's loopback address can be started.", defaultTunnelTime, maxTunnelTime), Annotations: changes}, server.startTunnel)
	mcp.AddTool(srv, &mcp.Tool{Name: toolStopTunnel, Description: "Stop a tunnel this MCP session started.", Annotations: changes}, server.stopTunnel)
}

func startable(forward vault.Forward) bool {
	return forward.Kind != vault.ForwardRemote && sshx.Loopback(forward.BindAddr)
}

func (server *Server) sharedForwards(view View) []vault.Forward {
	hosts := map[string]bool{}

	for _, host := range shared(view) {
		hosts[host.ID] = true
	}

	var out []vault.Forward

	for _, forward := range view.Data().Forwards {
		if hosts[forward.HostID] {
			out = append(out, forward)
		}
	}

	return out
}

func findForward(list []vault.Forward, ref string) (vault.Forward, error) {
	ref = strings.TrimSpace(ref)

	if ref == "" {
		return vault.Forward{}, errTunnelEmpty
	}

	var found []vault.Forward

	for _, forward := range list {
		if forward.ID == ref {
			return forward, nil
		}

		if strings.EqualFold(forward.Label, ref) || strings.EqualFold(sshx.Describe(forward), ref) {
			found = append(found, forward)
		}
	}

	switch len(found) {
	case 0:
		return vault.Forward{}, fmt.Errorf("there's no tunnel %q on a host shared over MCP", ref)
	case 1:
		return found[0], nil
	}

	return vault.Forward{}, fmt.Errorf("several tunnels are called %q; use the id from list_tunnels", ref)
}

func (server *Server) tunnelOut(view View, forward vault.Forward) TunnelOut {
	tunnelOut := TunnelOut{ID: forward.ID, Label: forward.Label, Kind: forward.Kind, Route: sshx.Describe(forward), Startable: startable(forward)}

	if host, ok := hostByID(view, forward.HostID); ok {
		tunnelOut.Host = host.Title()
	}

	server.tun.mu.Lock()
	defer server.tun.mu.Unlock()

	if running, ok := server.tun.running[forward.ID]; ok {
		until := running.until.UTC()
		tunnelOut.Running, tunnelOut.Until, tunnelOut.Connections = true, &until, running.tunnel.Traffic().Conns
	}

	return tunnelOut
}

func hostByID(view View, id string) (vault.Host, bool) {
	index := slices.IndexFunc(view.Data().Hosts, func(host vault.Host) bool { return host.ID == id })

	if index < 0 {
		return vault.Host{}, false
	}

	return view.Data().Hosts[index], true
}

func (server *Server) recordTunnel(tool string, forward vault.Forward, ref string, err error) {
	record := Record{Time: server.now(), Tool: tool, Tunnel: ref, Outcome: OutcomeOK}

	if forward.ID != "" {
		record.Tunnel = sshx.Describe(forward)
	}

	if err != nil {
		record.Outcome, record.Error = OutcomeFail, err.Error()
	}

	server.log.Record(record)
}

func (server *Server) listTunnels(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, ListTunnelsOut, error) {
	view, err := server.load(tierTunnels)

	if err != nil {
		return nil, ListTunnelsOut{}, err
	}

	out := ListTunnelsOut{Tunnels: []TunnelOut{}}

	for _, forward := range server.sharedForwards(view) {
		out.Tunnels = append(out.Tunnels, server.tunnelOut(view, forward))
	}

	return nil, out, nil
}

func tunnelTime(minutes int) int {
	switch {
	case minutes <= 0:
		return defaultTunnelTime
	case minutes > maxTunnelTime:
		return maxTunnelTime
	}

	return minutes
}

func (server *Server) startTunnel(ctx context.Context, _ *mcp.CallToolRequest, in StartTunnelIn) (*mcp.CallToolResult, TunnelOut, error) {
	var forward vault.Forward
	out, err := server.start(ctx, in, &forward)
	server.recordTunnel(toolStartTunnel, forward, in.Tunnel, err)
	return nil, out, err
}

func (server *Server) start(ctx context.Context, in StartTunnelIn, forward *vault.Forward) (TunnelOut, error) {
	view, err := server.load(tierTunnels)

	if err != nil {
		return TunnelOut{}, err
	}

	if *forward, err = findForward(server.sharedForwards(view), in.Tunnel); err != nil {
		return TunnelOut{}, err
	}

	if forward.Kind == vault.ForwardRemote {
		return TunnelOut{}, errRemoteBind
	}

	if !startable(*forward) {
		return TunnelOut{}, errOpenBind
	}

	host, err := findHost(view, forward.HostID)

	if err != nil {
		return TunnelOut{}, err
	}

	server.tun.mu.Lock()
	_, already := server.tun.running[forward.ID]
	server.tun.mu.Unlock()

	if already {
		return server.tunnelOut(view, *forward), nil
	}

	tunnel, err := view.Forward(ctx, host, *forward)

	if err != nil {
		return TunnelOut{}, err
	}

	now := server.now()
	life := time.Duration(tunnelTime(in.Minutes)) * server.tun.minute
	started := &running{tunnel: tunnel, until: now.Add(life)}
	id := forward.ID

	server.tun.mu.Lock()

	if server.tun.running == nil {
		server.tun.running = map[string]*running{}
	}

	if _, raced := server.tun.running[id]; raced {
		server.tun.mu.Unlock()
		tunnel.Close()
		return server.tunnelOut(view, *forward), nil
	}

	server.tun.running[id] = started
	started.timer = time.AfterFunc(life, func() { server.drop(id, started) })
	watch := !server.tun.watch
	server.tun.watch = true
	server.tun.mu.Unlock()

	go func() {
		<-tunnel.Done()
		server.drop(id, started)
	}()

	if watch {
		go server.police()
	}

	return server.tunnelOut(view, *forward), nil
}

func (server *Server) drop(id string, running *running) {
	server.tun.mu.Lock()

	if cur, ok := server.tun.running[id]; !ok || cur != running {
		server.tun.mu.Unlock()
		return
	}

	delete(server.tun.running, id)
	server.tun.mu.Unlock()
	running.timer.Stop()
	running.tunnel.Close()
}

func (server *Server) stopTunnel(_ context.Context, _ *mcp.CallToolRequest, in TunnelIn) (*mcp.CallToolResult, TunnelOut, error) {
	var forward vault.Forward
	out, err := server.stop(in, &forward)
	server.recordTunnel(toolStopTunnel, forward, in.Tunnel, err)
	return nil, out, err
}

func (server *Server) stop(in TunnelIn, forward *vault.Forward) (TunnelOut, error) {
	view, err := server.load(tierTunnels)

	if err != nil {
		return TunnelOut{}, err
	}

	if *forward, err = findForward(server.sharedForwards(view), in.Tunnel); err != nil {
		return TunnelOut{}, err
	}

	server.tun.mu.Lock()
	running, ok := server.tun.running[forward.ID]
	server.tun.mu.Unlock()

	if !ok {
		return TunnelOut{}, errNotRunning
	}

	server.drop(forward.ID, running)
	return server.tunnelOut(view, *forward), nil
}

func (server *Server) allowed() map[string]bool {
	view, err := server.backend()

	if err != nil {
		return nil
	}

	policy := view.Policy()

	if !policy.Enabled || !policy.Read || !policy.Tunnels || !policy.Scoped() {
		return nil
	}

	ids := map[string]bool{}

	for _, forward := range server.sharedForwards(view) {
		if startable(forward) {
			ids[forward.ID] = true
		}
	}

	return ids
}

func (server *Server) police() {
	tick := time.NewTicker(server.tun.recheck)
	defer tick.Stop()

	for {
		select {
		case <-server.tun.quit:
			return
		case <-tick.C:
		}

		ok := server.allowed()
		server.tun.mu.Lock()
		var gone []string

		for id := range server.tun.running {
			if !ok[id] {
				gone = append(gone, id)
			}
		}

		rs := make([]*running, len(gone))

		for index, id := range gone {
			rs[index] = server.tun.running[id]
		}

		server.tun.mu.Unlock()

		for index, id := range gone {
			server.drop(id, rs[index])
		}
	}
}

func (server *Server) Close() {
	server.tun.once.Do(func() { close(server.tun.quit) })
	server.tun.mu.Lock()
	all := make(map[string]*running, len(server.tun.running))

	for id, running := range server.tun.running {
		all[id] = running
	}

	server.tun.mu.Unlock()

	for id, running := range all {
		server.drop(id, running)
	}
}
