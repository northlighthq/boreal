package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/northlighthq/windgate/internal/core/access"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/remotefs"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	dialTimeout  = 20 * time.Second
	maxJumpDepth = 5
)

var (
	ErrNoVault      = errors.New("Windgate isn't set up on this computer yet. Open Windgate once first")
	errUnsharedJump = errors.New("this host connects through a jump host that isn't shared over MCP. Share its folder too, or remove the jump host")
	ErrPassword     = errors.New("Windgate's vault is protected by a master password, which an MCP client can't type. Unlock it with Windows in Windgate › Settings › Security to use MCP")
	errNewHostKey   = errors.New("this server's key isn't trusted yet. Connect to it once from Windgate and accept its key")
	errHostKeyMoved = errors.New("this server's key changed since Windgate last connected, which can mean someone is pretending to be it. Windgate didn't connect. Connect from Windgate, check the new key and accept it only if you expected the change")
)

type keyCheck struct {
	changed bool
}

func (check *keyCheck) reject(hostKeyInfo sshx.HostKeyInfo) bool {
	check.changed = check.changed || hostKeyInfo.Changed
	return false
}

func (check *keyCheck) err() error {
	if check.changed {
		return errHostKeyMoved
	}

	return errNewHostKey
}

type View interface {
	Policy() vault.MCPPolicy
	Data() vault.Data
	Files(ctx context.Context, host vault.Host) (access.Files, io.Closer, error)
	AgentKeys(host vault.Host) []string
	Run(ctx context.Context, host vault.Host, cmd string, timeout time.Duration) (sshx.RunResult, error)
	Browse(ctx context.Context, host vault.Host) (remotefs.FS, io.Closer, error)
	Forward(ctx context.Context, host vault.Host, forward vault.Forward) (Tunnel, error)
}

type Backend func() (View, error)

type live struct {
	vault    *vault.Vault
	settings config.Settings
}

func Live() (View, error) {
	dir, err := config.Dir()

	if err != nil {
		return nil, err
	}

	if _, err := os.Stat(filepath.Join(dir, vault.FileName)); err != nil {
		return nil, ErrNoVault
	}

	store, err := vault.Open()

	switch {
	case errors.Is(err, vault.ErrNeedUnlock):
		return nil, ErrPassword
	case err != nil:
		return nil, err
	case store.Locked():
		return nil, ErrPassword
	}

	return &live{vault: store, settings: config.Load()}, nil
}

func (live *live) Policy() vault.MCPPolicy { return live.vault.MCP() }

func (live *live) Data() vault.Data { return live.vault.Snapshot() }

func (live *live) AgentKeys(host vault.Host) []string {
	info, err := sshx.InspectAgent(host.Agent)

	if err != nil {
		return nil
	}

	out := make([]string, 0, len(info.Keys))

	for _, agentKey := range info.Keys {
		out = append(out, agentKey.Fingerprint)
	}

	return out
}

func (live *live) target(host vault.Host, depth int) (sshx.Target, error) {
	target := sshx.Target{Host: host}

	if host.Auth == vault.AuthKey && host.KeyID != "" {
		if key, ok := live.vault.Key(host.KeyID); ok {
			target.Key = &key
		}
	}

	if host.JumpID != "" && host.JumpID != host.ID && depth < maxJumpDepth {
		if jump, ok := live.vault.Host(host.JumpID); ok {
			if !live.vault.MCP().Allows(jump) {
				return target, errUnsharedJump
			}

			jt, err := live.target(jump, depth+1)

			if err != nil {
				return target, err
			}

			target.Jump = &jt
		}
	}

	return target, nil
}

type closers []io.Closer

func (closers closers) Close() error {
	for index := len(closers) - 1; index >= 0; index-- {
		closers[index].Close()
	}

	return nil
}

func (live *live) connect(ctx context.Context, host vault.Host) (*sshx.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()

	var keys keyCheck
	hooks := sshx.Hooks{ConfirmHostKey: keys.reject, KnownHosts: sshx.SystemHosts{Read: live.settings.SystemKnownHosts}}
	target, err := live.target(host, 0)

	if err != nil {
		return nil, err
	}

	client, err := sshx.Dial(ctx, target, live.vault, hooks, 0)

	if errors.Is(err, sshx.ErrHostKeyRejected) {
		return nil, keys.err()
	}

	if err != nil {
		title, hint := sshx.Explain(err, host.Port)
		return nil, errors.New(title + ". " + hint)
	}

	return client, nil
}

func (live *live) Run(ctx context.Context, host vault.Host, cmd string, timeout time.Duration) (sshx.RunResult, error) {
	client, err := live.connect(ctx, host)

	if err != nil {
		return sshx.RunResult{}, err
	}

	defer client.Close()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return client.Run(ctx, cmd, sshx.MaxRunOutput)
}

func (live *live) Files(ctx context.Context, host vault.Host) (access.Files, io.Closer, error) {
	client, err := live.connect(ctx, host)

	if err != nil {
		return nil, nil, err
	}

	files, err := sshx.OpenSFTP(client)

	if err != nil {
		client.Close()
		return nil, nil, errors.New("the server doesn't offer SFTP, which Windgate needs to edit authorized_keys")
	}

	return access.Remote(files.Client), closers{client, files}, nil
}

func (live *live) Browse(ctx context.Context, host vault.Host) (remotefs.FS, io.Closer, error) {
	client, err := live.connect(ctx, host)

	if err != nil {
		return nil, nil, err
	}

	files, err := sshx.OpenSFTP(client)

	if err != nil {
		client.Close()
		return nil, nil, errors.New("the server doesn't offer SFTP, which Windgate needs to work with files")
	}

	return remotefs.New(files.Client), closers{client, files}, nil
}

type liveTunnel struct {
	*sshx.Tunnel
	client *sshx.Client
	done   chan struct{}
	once   sync.Once
}

func (tunnel *liveTunnel) Done() <-chan struct{} { return tunnel.done }

func (tunnel *liveTunnel) Close() error {
	err := tunnel.Tunnel.Close()
	tunnel.client.Close()
	tunnel.once.Do(func() { close(tunnel.done) })
	return err
}

func (live *live) Forward(ctx context.Context, host vault.Host, forward vault.Forward) (Tunnel, error) {
	client, err := live.connect(ctx, host)

	if err != nil {
		return nil, err
	}

	tun, err := sshx.StartForward(client, forward)

	if err != nil {
		client.Close()
		return nil, fmt.Errorf("couldn't start the tunnel: %w", err)
	}

	tunnel := &liveTunnel{Tunnel: tun, client: client, done: make(chan struct{})}

	go func() {
		select {
		case <-tun.Done():
		case <-wait(client):
		}

		tunnel.Close()
	}()

	return tunnel, nil
}

func wait(client *sshx.Client) <-chan struct{} {
	done := make(chan struct{})

	go func() {
		client.Wait()
		close(done)
	}()

	return done
}
