package sshx

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

const (
	AgentNone        = "none"
	agentEnv         = "SSH_AUTH_SOCK"
	windowsAgentPipe = `\\.\pipe\openssh-ssh-agent`
	localPipePrefix  = `\\.\pipe\`
	pageantName      = "Pageant"
	maxAgentTries    = 5
)

var knownAgents = map[string][]string{
	"darwin": {
		"Library/Group Containers/2BUA8C4S2C.com.1password/t/agent.sock",
		"Library/Containers/com.bitwarden.desktop/Data/.bitwarden-ssh-agent.sock",
	},
	"linux": {
		".1password/agent.sock",
		".bitwarden-ssh-agent.sock",
	},
}

var (
	ErrNoAgent     = errors.New("no SSH agent found")
	ErrAgentOff    = errors.New("the SSH agent is turned off for this host")
	ErrRemoteAgent = errors.New("the SSH agent must be on this computer")
)

type AgentKey struct {
	Type        string
	Comment     string
	Fingerprint string
}

type AgentInfo struct {
	Path string
	Keys []AgentKey
}

func LocalAgentPath(path string) bool {
	path = strings.TrimSpace(path)

	if strings.HasPrefix(path, "//") {
		return false
	}

	if !strings.HasPrefix(path, `\`) {
		return true
	}

	return localPipe(path)
}

func localPipe(path string) bool {
	return len(path) > len(localPipePrefix) && strings.EqualFold(path[:len(localPipePrefix)], localPipePrefix)
}

func expandAgentPath(path string) string {
	path = strings.TrimSpace(path)

	if path == agentEnv || path == "$"+agentEnv {
		return os.Getenv(agentEnv)
	}

	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}

	if localPipe(path) {
		return path
	}

	return os.ExpandEnv(path)
}

func agentCandidates(want string) ([]string, error) {
	want = strings.TrimSpace(want)

	if strings.EqualFold(want, AgentNone) {
		return nil, ErrAgentOff
	}

	if want != "" {
		path := expandAgentPath(want)

		if path == "" {
			return nil, ErrNoAgent
		}

		if !LocalAgentPath(path) {
			return nil, ErrRemoteAgent
		}

		return []string{path}, nil
	}

	if runtime.GOOS == "windows" {
		return []string{windowsAgentPipe, pageantName}, nil
	}

	var out []string

	if sock := os.Getenv(agentEnv); sock != "" {
		out = append(out, sock)
	}

	home, err := os.UserHomeDir()

	if err != nil {
		return out, nil
	}

	for _, rel := range knownAgents[runtime.GOOS] {
		path := filepath.Join(home, rel)

		if _, err := os.Stat(path); err == nil {
			out = append(out, path)
		}
	}

	return out, nil
}

func openAgentPath(path string) (io.ReadWriteCloser, error) {
	if path == pageantName {
		return dialPageant()
	}

	if runtime.GOOS == "windows" && localPipe(path) {
		return os.OpenFile(path, os.O_RDWR, 0)
	}

	return net.Dial("unix", path)
}

func openAgent(want string) (io.ReadWriteCloser, string, error) {
	paths, err := agentCandidates(want)

	if err != nil {
		return nil, "", err
	}

	err = ErrNoAgent

	for _, path := range paths {
		rw, dialErr := openAgentPath(path)

		if dialErr == nil {
			return rw, path, nil
		}

		err = fmt.Errorf("%s: %w", path, dialErr)
	}

	return nil, "", err
}

func dialAgent(want string) (agent.ExtendedAgent, func(), error) {
	rw, _, err := openAgent(want)

	if err != nil {
		return nil, nil, err
	}

	return agent.NewClient(rw), func() { rw.Close() }, nil
}

func AgentName(path string) string {
	lower := strings.ToLower(path)

	switch {
	case path == pageantName:
		return pageantName
	case strings.Contains(lower, "1password"):
		return "1Password"
	case strings.Contains(lower, "bitwarden"):
		return "Bitwarden"
	case strings.EqualFold(path, windowsAgentPipe):
		return "the OpenSSH agent pipe"
	}

	return path
}

func AgentPath(want string) (string, bool) {
	rw, path, err := openAgent(want)

	if err != nil {
		return "", false
	}

	rw.Close()
	return path, true
}

func InspectAgent(want string) (AgentInfo, error) {
	rw, path, err := openAgent(want)

	if err != nil {
		return AgentInfo{}, err
	}

	defer rw.Close()
	keys, err := agent.NewClient(rw).List()

	if err != nil {
		return AgentInfo{Path: path}, err
	}

	info := AgentInfo{Path: path, Keys: make([]AgentKey, 0, len(keys))}

	for _, key := range keys {
		info.Keys = append(info.Keys, AgentKey{Type: key.Type(), Comment: key.Comment, Fingerprint: ssh.FingerprintSHA256(key)})
	}

	return info, nil
}

func agentSigners(ag agent.Agent, want string, progress func(string)) func() ([]ssh.Signer, error) {
	return func() ([]ssh.Signer, error) {
		signers, err := ag.Signers()

		if err != nil {
			return nil, err
		}

		if want == "" {
			if len(signers) > maxAgentTries {
				progress(fmt.Sprintf("The agent has %d keys and servers usually stop after 6 tries. If this fails, pick one in the host editor.", len(signers)))
			}

			return signers, nil
		}

		for _, signer := range signers {
			if ssh.FingerprintSHA256(signer.PublicKey()) == want {
				return []ssh.Signer{signer}, nil
			}
		}

		progress("The key chosen for this host isn't in the agent. Unlock the agent or pick another key in the host editor.")
		return nil, nil
	}
}
