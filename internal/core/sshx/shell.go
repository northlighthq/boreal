package sshx

import (
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/northlighthq/windgate/internal/core/vault"
)

const tmuxFallback = `exec "${SHELL:-sh}" -l`

var tmuxName = strings.NewReplacer(".", "_", ":", "_")

type Shell struct {
	sess   *ssh.Session
	stdin  io.WriteCloser
	stdout io.Reader
}

func OpenShell(client *Client, cols, rows int, host vault.Host) (*Shell, error) {
	sess, err := client.NewSession()

	if err != nil {
		return nil, err
	}

	if host.ForwardAgent {
		if err := client.forwardAgent(sess, host.Agent); err != nil {
			sess.Close()
			return nil, err
		}
	}

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}

	if err := sess.RequestPty(termType, rows, cols, modes); err != nil {
		sess.Close()
		return nil, err
	}

	sess.Setenv("COLORTERM", "truecolor")
	sess.Setenv("TERM_PROGRAM", "Windgate")

	stdin, err := sess.StdinPipe()

	if err != nil {
		sess.Close()
		return nil, err
	}

	stdout, err := sess.StdoutPipe()

	if err != nil {
		sess.Close()
		return nil, err
	}

	sess.Stderr = io.Discard

	if err := start(sess, host); err != nil {
		sess.Close()
		return nil, err
	}

	return &Shell{sess: sess, stdin: stdin, stdout: stdout}, nil
}

func start(sess *ssh.Session, host vault.Host) error {
	if host.Tmux == "" {
		return sess.Shell()
	}

	return sess.Start(TmuxCommand(host.Tmux, host.StartupCommand))
}

func TmuxCommand(name, startup string) string {
	name = tmuxName.Replace(name)
	target := shellQuote("=" + name)
	create := "tmux new-session -d -s " + shellQuote(name)

	if startup = strings.TrimSpace(startup); startup != "" {
		create += " && tmux send-keys -t " + shellQuote("="+name+":") + " " + shellQuote(startup) + " Enter"
	}

	script := "if command -v tmux >/dev/null 2>&1; then tmux has-session -t " + target + " 2>/dev/null || { " + create + "; }; exec tmux attach-session -t " + target + "; else " + tmuxFallback + "; fi"
	return "exec sh -c " + shellQuote(script)
}

func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

func (shell *Shell) Read(data []byte) (int, error) {
	return shell.stdout.Read(data)
}

func (shell *Shell) Write(data []byte) (int, error) {
	return shell.stdin.Write(data)
}

func (shell *Shell) Resize(cols, rows int) error {
	return shell.sess.WindowChange(rows, cols)
}

func (shell *Shell) Close() error {
	return shell.sess.Close()
}

func (client *Client) forwardAgent(sess *ssh.Session, want string) error {
	client.agentOnce.Do(func() {
		ag, closeAgent, err := dialAgent(want)

		if err != nil {
			client.agentErr = fmt.Errorf("agent forwarding: %w", err)
			return
		}

		if err := agent.ForwardToAgent(client.Client, ag); err != nil {
			closeAgent()
			client.agentErr = fmt.Errorf("agent forwarding: %w", err)
			return
		}

		client.agentClose = closeAgent
	})

	if client.agentErr != nil {
		return client.agentErr
	}

	return agent.RequestAgentForwarding(sess)
}
