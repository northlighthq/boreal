package vault

import (
	"slices"
	"strings"
)

const RootFolder = "/"

type MCPPolicy struct {
	Enabled    bool     `json:"enabled,omitempty"`
	Read       bool     `json:"read,omitempty"`
	Access     bool     `json:"access,omitempty"`
	Execute    bool     `json:"execute,omitempty"`
	Files      bool     `json:"files,omitempty"`
	WriteFiles bool     `json:"writeFiles,omitempty"`
	Tunnels    bool     `json:"tunnels,omitempty"`
	AllHosts   bool     `json:"allHosts,omitempty"`
	Folders    []string `json:"folders,omitempty"`
}

func (policy MCPPolicy) Allows(host Host) bool {
	if !policy.Enabled {
		return false
	}

	if policy.AllHosts {
		return true
	}

	for _, folder := range policy.Folders {
		switch {
		case folder == RootFolder && host.Group == "":
			return true
		case folder != RootFolder && folder != "" && (host.Group == folder || strings.HasPrefix(host.Group, folder+FolderSep)):
			return true
		}
	}

	return false
}

func (policy MCPPolicy) Scoped() bool {
	return policy.AllHosts || len(policy.Folders) > 0
}

func (vault *Vault) MCP() MCPPolicy {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	policy := vault.data.MCP
	policy.Folders = slices.Clone(policy.Folders)
	return policy
}

func (vault *Vault) SetMCP(policy MCPPolicy) error {
	policy.Folders = slices.Compact(slices.Sorted(slices.Values(policy.Folders)))

	return vault.update(func(data *Data) {
		data.MCP = policy
	})
}
