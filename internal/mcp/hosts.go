package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/northlighthq/windgate/internal/core/vault"
)

type HostOut struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Address string   `json:"address"`
	Port    int      `json:"port"`
	User    string   `json:"user"`
	Folder  string   `json:"folder,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	OS      string   `json:"os,omitempty"`
	Auth    string   `json:"auth"`
	Jump    string   `json:"jump,omitempty"`
}

type ListHostsIn struct {
	Folder string `json:"folder,omitempty" jsonschema:"only hosts in this folder and its subfolders"`
	Query  string `json:"query,omitempty" jsonschema:"only hosts whose label, address or tags contain this text"`
}

type ListHostsOut struct {
	Hosts []HostOut `json:"hosts"`
}

func shared(view View) []vault.Host {
	policy := view.Policy()
	var out []vault.Host

	for _, host := range view.Data().Hosts {
		if policy.Allows(host) {
			out = append(out, host)
		}
	}

	return out
}

func hostOut(host vault.Host, data vault.Data, policy vault.MCPPolicy) HostOut {
	out := HostOut{ID: host.ID, Label: host.Title(), Address: host.Address, Port: host.Port, User: host.Username, Folder: host.Group, Tags: host.Tags, OS: host.OS, Auth: host.Auth}

	if out.Port == 0 {
		out.Port = 22
	}

	if index := slices.IndexFunc(data.Hosts, func(candidate vault.Host) bool { return candidate.ID == host.JumpID }); index >= 0 && policy.Allows(data.Hosts[index]) {
		out.Jump = data.Hosts[index].Title()
	}

	return out
}

func inFolder(host vault.Host, folder string) bool {
	return folder == "" || host.Group == folder || strings.HasPrefix(host.Group, folder+vault.FolderSep)
}

func (server *Server) listHosts(_ context.Context, _ *mcp.CallToolRequest, in ListHostsIn) (*mcp.CallToolResult, ListHostsOut, error) {
	out, err := server.doListHosts(in)
	server.record(toolListHosts, "", "", err)
	return nil, out, err
}

func (server *Server) doListHosts(in ListHostsIn) (ListHostsOut, error) {
	view, err := server.load(tierRead)

	if err != nil {
		return ListHostsOut{}, err
	}

	data := view.Data()
	query := strings.ToLower(strings.TrimSpace(in.Query))
	out := ListHostsOut{Hosts: []HostOut{}}

	for _, host := range shared(view) {
		if !inFolder(host, in.Folder) {
			continue
		}

		text := strings.ToLower(host.Title() + " " + host.Address + " " + strings.Join(host.Tags, " "))

		if query != "" && !strings.Contains(text, query) {
			continue
		}

		out.Hosts = append(out.Hosts, hostOut(host, data, view.Policy()))
	}

	return out, nil
}

type HostIn struct {
	Host string `json:"host" jsonschema:"id or label of a host from list_hosts"`
}

func findHost(view View, ref string) (vault.Host, error) {
	ref = strings.TrimSpace(ref)
	var found []vault.Host

	for _, host := range shared(view) {
		if host.ID == ref {
			return host, nil
		}

		if strings.EqualFold(host.Title(), ref) {
			found = append(found, host)
		}
	}

	switch len(found) {
	case 0:
		return vault.Host{}, fmt.Errorf("there's no host %q shared over MCP", ref)
	case 1:
		return found[0], nil
	}

	return vault.Host{}, fmt.Errorf("several hosts are called %q; use the id from list_hosts", ref)
}

func portOf(host vault.Host) int {
	if host.Port <= 0 {
		return defaultPort
	}

	return host.Port
}

func sameLogin(first, second vault.Host) bool {
	return first.ID == second.ID || strings.EqualFold(first.Address, second.Address) && portOf(first) == portOf(second) && first.Username == second.Username
}
