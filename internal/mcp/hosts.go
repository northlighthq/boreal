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

func shared(v View) []vault.Host {
	p := v.Policy()
	var out []vault.Host

	for _, h := range v.Data().Hosts {
		if p.Allows(h) {
			out = append(out, h)
		}
	}

	return out
}

func hostOut(h vault.Host, d vault.Data, p vault.MCPPolicy) HostOut {
	o := HostOut{ID: h.ID, Label: h.Title(), Address: h.Address, Port: h.Port, User: h.Username, Folder: h.Group, Tags: h.Tags, OS: h.OS, Auth: h.Auth}

	if o.Port == 0 {
		o.Port = 22
	}

	if i := slices.IndexFunc(d.Hosts, func(x vault.Host) bool { return x.ID == h.JumpID }); i >= 0 && p.Allows(d.Hosts[i]) {
		o.Jump = d.Hosts[i].Title()
	}

	return o
}

func inFolder(h vault.Host, folder string) bool {
	return folder == "" || h.Group == folder || strings.HasPrefix(h.Group, folder+vault.FolderSep)
}

func (s *Server) listHosts(_ context.Context, _ *mcp.CallToolRequest, in ListHostsIn) (*mcp.CallToolResult, ListHostsOut, error) {
	out, err := s.doListHosts(in)
	s.record(toolListHosts, "", "", err)
	return nil, out, err
}

func (s *Server) doListHosts(in ListHostsIn) (ListHostsOut, error) {
	v, err := s.load(tierRead)

	if err != nil {
		return ListHostsOut{}, err
	}

	d := v.Data()
	q := strings.ToLower(strings.TrimSpace(in.Query))
	out := ListHostsOut{Hosts: []HostOut{}}

	for _, h := range shared(v) {
		if !inFolder(h, in.Folder) {
			continue
		}

		text := strings.ToLower(h.Title() + " " + h.Address + " " + strings.Join(h.Tags, " "))

		if q != "" && !strings.Contains(text, q) {
			continue
		}

		out.Hosts = append(out.Hosts, hostOut(h, d, v.Policy()))
	}

	return out, nil
}

type HostIn struct {
	Host string `json:"host" jsonschema:"id or label of a host from list_hosts"`
}

func findHost(v View, ref string) (vault.Host, error) {
	ref = strings.TrimSpace(ref)
	var found []vault.Host

	for _, h := range shared(v) {
		if h.ID == ref {
			return h, nil
		}

		if strings.EqualFold(h.Title(), ref) {
			found = append(found, h)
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

func portOf(h vault.Host) int {
	if h.Port <= 0 {
		return defaultPort
	}

	return h.Port
}

func sameLogin(a, b vault.Host) bool {
	return a.ID == b.ID || strings.EqualFold(a.Address, b.Address) && portOf(a) == portOf(b) && a.Username == b.Username
}
