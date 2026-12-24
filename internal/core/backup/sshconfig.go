package backup

import (
	"strconv"

	"github.com/northlighthq/windgate/internal/core/sshconfig"
	"github.com/northlighthq/windgate/internal/core/vault"
)

func SSHConfig(hosts []vault.Host) []byte {
	aliases := map[string]string{}
	used := map[string]bool{}

	for _, host := range hosts {
		base := sshconfig.Alias(host.Title())
		alias := base

		for count := 2; used[alias]; count++ {
			alias = base + "-" + strconv.Itoa(count)
		}

		used[alias] = true
		aliases[host.ID] = alias
	}

	entries := make([]sshconfig.Entry, 0, len(hosts))

	for _, host := range hosts {
		entry := sshconfig.Entry{
			Alias:          aliases[host.ID],
			HostName:       host.Address,
			User:           host.Username,
			Port:           host.Port,
			IdentitiesOnly: host.IdentitiesOnly,
			ForwardAgent:   host.ForwardAgent,
			Agent:          host.Agent,
			ProxyCommand:   host.ProxyCommand,
		}

		if alias, ok := aliases[host.JumpID]; ok {
			entry.Jump = []string{alias}
		}

		entries = append(entries, entry)
	}

	return []byte(sshconfig.Format(entries))
}
