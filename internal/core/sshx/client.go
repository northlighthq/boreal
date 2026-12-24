package sshx

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	dialTimeout = 15 * time.Second
	termType    = "xterm-256color"
)

var ErrHostKeyRejected = errors.New("server key rejected")

type HostKeyInfo struct {
	Host           string
	KeyType        string
	Fingerprint    string
	Changed        bool
	OldFingerprint string
}

type Hooks struct {
	ConfirmHostKey func(HostKeyInfo) bool
	AskPassword    func(prompt string) (string, bool)
	KeyPassphrase  func(key vault.Key) (string, bool)
	Progress       func(msg string)
	KnownHosts     SystemHosts
}

type Target struct {
	Host vault.Host
	Key  *vault.Key
	Jump *Target
}

type Client struct {
	*ssh.Client
	jump    *Client
	stop    chan struct{}
	closeMu sync.Once

	agentOnce  sync.Once
	agentErr   error
	agentClose func()
}

func (client *Client) Close() error {
	client.closeMu.Do(func() {
		close(client.stop)
		client.Client.Close()

		if client.jump != nil {
			client.jump.Close()
		}

		if client.agentClose != nil {
			client.agentClose()
		}
	})
	return nil
}

func Dial(ctx context.Context, target Target, store *vault.Vault, hooks Hooks, keepAlive time.Duration) (*Client, error) {
	progress := hooks.Progress

	if progress == nil {
		progress = func(string) {}
	}

	addr := net.JoinHostPort(target.Host.Address, strconv.Itoa(port(target.Host)))

	var jump *Client
	var conn net.Conn
	var err error

	if target.Jump != nil {
		progress(fmt.Sprintf("Connecting to jump host %s…", target.Jump.Host.Title()))
		jump, err = Dial(ctx, *target.Jump, store, hooks, keepAlive)

		if err != nil {
			return nil, fmt.Errorf("jump host %s: %w", target.Jump.Host.Title(), err)
		}

		progress(fmt.Sprintf("Opening tunnel to %s…", addr))
		conn, err = jump.Dial("tcp", addr)
	} else if target.Host.ProxyCommand != "" {
		progress(fmt.Sprintf("Starting the proxy command for %s…", addr))
		conn, err = proxyConn(target.Host)
	} else {
		progress(fmt.Sprintf("Connecting to %s…", addr))
		dialer := net.Dialer{Timeout: dialTimeout}
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}

	if err != nil {
		if jump != nil {
			jump.Close()
		}

		return nil, err
	}

	auths, cleanup := authMethods(target, hooks)
	defer cleanup()

	cfg := &ssh.ClientConfig{
		User:            username(target.Host),
		Auth:            auths,
		HostKeyCallback: hostKeyCallback(store, hooks),
		Timeout:         dialTimeout,
	}

	progress("Authenticating…")
	abort := context.AfterFunc(ctx, func() { conn.Close() })
	clientConn, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)

	if !abort() && err == nil {
		clientConn.Close()
		err = ctx.Err()
	}

	if err != nil && ctx.Err() != nil {
		err = fmt.Errorf("%w: %w", ctx.Err(), err)
	}

	if err != nil {
		conn.Close()

		if jump != nil {
			jump.Close()
		}

		return nil, err
	}

	client := &Client{Client: ssh.NewClient(clientConn, chans, reqs), jump: jump, stop: make(chan struct{})}

	if keepAlive > 0 {
		go client.keepAlive(keepAlive)
	}

	return client, nil
}

func (client *Client) keepAlive(every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if _, _, err := client.SendRequest("keepalive@openssh.com", true, nil); err != nil {
				client.Close()
				return
			}
		case <-client.stop:
			return
		}
	}
}

func port(host vault.Host) int {
	if host.Port == 0 {
		return 22
	}

	return host.Port
}

func username(host vault.Host) string {
	if host.Username != "" {
		return host.Username
	}

	if address := os.Getenv("USERNAME"); address != "" {
		return address
	}

	return os.Getenv("USER")
}

func authMethods(target Target, hooks Hooks) ([]ssh.AuthMethod, func()) {
	var methods []ssh.AuthMethod
	cleanup := func() {}

	progress := func(msg string) {
		if hooks.Progress != nil {
			hooks.Progress(msg)
		}
	}

	keyTried, warned := false, false

	if target.Host.Username == "" {
		progress(fmt.Sprintf("No username set for this host: logging in as “%s”. Edit the host to set the right user.", username(target.Host)))
	}

	switch target.Host.Auth {
	case vault.AuthKey:
		switch {
		case target.Key == nil:
			progress("This host has no key selected: edit it and choose one in Keychain.")
		default:
			signers, err := Signers(*target.Key, hooks)

			if err != nil {
				progress(fmt.Sprintf("Couldn't load the key “%s”: %v", target.Key.Label, err))
				break
			}

			progress(fmt.Sprintf("Trying key “%s”…", target.Key.Label))
			methods = append(methods, ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
				keyTried = true
				return signers, nil
			}))
		}
	case vault.AuthPassword:
		if target.Host.Password != "" {
			methods = append(methods, ssh.Password(target.Host.Password))
		}
	}

	onlyKey := target.Host.IdentitiesOnly && target.Host.Auth == vault.AuthKey && target.Key != nil

	if !onlyKey {
		if ag, closeFn, err := dialAgent(target.Host.Agent); err == nil {
			methods = append(methods, ssh.PublicKeysCallback(agentSigners(ag, target.Host.AgentKey, progress)))
			cleanup = closeFn
		}
	}

	if hooks.AskPassword != nil {
		ask := func() (string, error) {
			if keyTried && !warned {
				warned = true
				progress(fmt.Sprintf("The server didn't accept the key “%s”. Add its public key to ~/.ssh/authorized_keys on the server.", target.Key.Label))
			}

			pw, ok := hooks.AskPassword(fmt.Sprintf("Password for %s@%s", username(target.Host), target.Host.Address))

			if !ok {
				return "", errors.New("cancelled")
			}

			return pw, nil
		}
		methods = append(methods,
			ssh.RetryableAuthMethod(ssh.PasswordCallback(ask), 3),
			ssh.RetryableAuthMethod(ssh.KeyboardInteractive(func(name, instruction string, questions []string, echos []bool) ([]string, error) {
				answers := make([]string, len(questions))

				for index, question := range questions {
					address, ok := hooks.AskPassword(question)

					if !ok {
						return nil, errors.New("cancelled")
					}

					answers[index] = address
				}

				return answers, nil
			}), 3),
		)
	}

	return methods, cleanup
}

func hostKeyCallback(store *vault.Vault, hooks Hooks) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		fp := ssh.FingerprintSHA256(key)
		encoded := base64.StdEncoding.EncodeToString(key.Marshal())
		verdict, systemKey := systemUnknown, ssh.PublicKey(nil)

		if hooks.KnownHosts.Read {
			verdict, systemKey = checkSystem(hostname, remote, key)
		}

		if verdict == systemRevoked {
			return ErrHostKeyRevoked
		}

		known, ok := store.KnownHost(hostname)

		if ok && known.Key == encoded {
			return nil
		}

		if verdict == systemTrusted && !ok {
			return nil
		}

		info := HostKeyInfo{Host: hostname, KeyType: key.Type(), Fingerprint: fp}

		switch {
		case ok:
			info.Changed = true
			info.OldFingerprint = known.Fingerprint
		case verdict == systemChanged:
			info.Changed = true
			info.OldFingerprint = ssh.FingerprintSHA256(systemKey)
		}

		if hooks.ConfirmHostKey == nil || !hooks.ConfirmHostKey(info) {
			return ErrHostKeyRejected
		}

		if hooks.KnownHosts.Write && verdict != systemTrusted {
			addToKnownHosts(hostname, key)
		}

		return store.TrustHost(vault.KnownHost{Host: hostname, KeyType: key.Type(), Key: encoded, Fingerprint: fp})
	}
}

func User(host vault.Host) string { return username(host) }
