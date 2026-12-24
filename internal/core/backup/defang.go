package backup

import (
	"slices"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
)

func Defang(data *vault.Data) []string {
	var touched []string

	for index := range data.Hosts {
		host := &data.Hosts[index]

		remote := !sshx.LocalAgentPath(host.Agent)

		if host.ProxyCommand == "" && host.StartupCommand == "" && !host.ForwardAgent && !remote {
			continue
		}

		host.ProxyCommand, host.StartupCommand, host.ForwardAgent = "", "", false

		if remote {
			host.Agent = ""
		}
		touched = append(touched, host.Title())
	}

	for index := range data.Forwards {
		forward := &data.Forwards[index]

		if !forward.OnStart && sshx.Loopback(forward.BindAddr) {
			continue
		}

		forward.OnStart = false

		if !sshx.Loopback(forward.BindAddr) {
			forward.BindAddr = ""
		}

		touched = append(touched, forward.Label)
	}

	return touched
}

func NewKnownHosts(have, in []vault.KnownHost) (kept, unknown []vault.KnownHost) {
	for _, candidate := range in {
		seen := slices.ContainsFunc(have, func(existing vault.KnownHost) bool { return existing.Host == candidate.Host })

		if seen {
			kept = append(kept, candidate)
			continue
		}

		unknown = append(unknown, candidate)
	}

	return kept, unknown
}
