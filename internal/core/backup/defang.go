package backup

import (
	"slices"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
)

func Defang(d *vault.Data) []string {
	var touched []string

	for i := range d.Hosts {
		h := &d.Hosts[i]

		remote := !sshx.LocalAgentPath(h.Agent)

		if h.ProxyCommand == "" && h.StartupCommand == "" && !h.ForwardAgent && !remote {
			continue
		}

		h.ProxyCommand, h.StartupCommand, h.ForwardAgent = "", "", false

		if remote {
			h.Agent = ""
		}
		touched = append(touched, h.Title())
	}

	for i := range d.Forwards {
		f := &d.Forwards[i]

		if !f.OnStart && sshx.Loopback(f.BindAddr) {
			continue
		}

		f.OnStart = false

		if !sshx.Loopback(f.BindAddr) {
			f.BindAddr = ""
		}

		touched = append(touched, f.Label)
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
