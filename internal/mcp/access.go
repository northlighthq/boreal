package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/northlighthq/windgate/internal/core/access"
	"github.com/northlighthq/windgate/internal/core/vault"
	"golang.org/x/crypto/ssh"
)

type AccessEntry struct {
	Fingerprint string   `json:"fingerprint"`
	Type        string   `json:"type"`
	Comment     string   `json:"comment,omitempty"`
	Options     []string `json:"options,omitempty"`
	KeyID       string   `json:"keyId,omitempty"`
	KeyLabel    string   `json:"keyLabel,omitempty"`
	Line        int      `json:"line"`
}

type AccessOut struct {
	Host    string        `json:"host"`
	Entries []AccessEntry `json:"entries"`
}

func entries(content []byte, data vault.Data) []AccessEntry {
	byFP := map[string]vault.Key{}

	for _, key := range data.Keys {
		if fp := fingerprint(key); fp != "" {
			byFP[fp] = key
		}
	}

	out := []AccessEntry{}

	for _, entry := range access.Parse(content) {
		accessEntry := AccessEntry{Fingerprint: entry.Fingerprint, Type: entry.Type, Comment: entry.Comment, Options: entry.Options, Line: entry.Line}

		if key, ok := byFP[entry.Fingerprint]; ok {
			accessEntry.KeyID, accessEntry.KeyLabel = key.ID, key.Label
		}

		out = append(out, accessEntry)
	}

	return out
}

func (server *Server) readAccess(ctx context.Context, view View, host vault.Host) (AccessOut, error) {
	files, closer, err := view.Files(ctx, host)

	if err != nil {
		return AccessOut{}, err
	}

	defer closer.Close()
	content, err := files.Read()

	if err != nil {
		return AccessOut{}, err
	}

	return AccessOut{Host: host.Title(), Entries: entries(content, view.Data())}, nil
}

func (server *Server) getAccess(ctx context.Context, _ *mcp.CallToolRequest, in HostIn) (*mcp.CallToolResult, AccessOut, error) {
	var out AccessOut
	view, err := server.load(tierRead)

	if err == nil {
		var host vault.Host

		if host, err = findHost(view, in.Host); err == nil {
			out, err = server.readAccess(ctx, view, host)
		}
	}

	server.record(toolGetAccess, in.Host, "", err)
	return nil, out, err
}

type AuditIn struct {
	Folder string `json:"folder,omitempty" jsonschema:"only hosts in this folder and its subfolders"`
}

type HostAccess struct {
	Host    string        `json:"host"`
	Entries []AccessEntry `json:"entries,omitempty"`
	Error   string        `json:"error,omitempty"`
}

type AuditOut struct {
	Hosts   []HostAccess `json:"hosts"`
	Skipped int          `json:"skipped,omitempty"`
}

func (server *Server) auditAccess(ctx context.Context, _ *mcp.CallToolRequest, in AuditIn) (*mcp.CallToolResult, AuditOut, error) {
	out := AuditOut{Hosts: []HostAccess{}}
	view, err := server.load(tierRead)

	if err == nil {
		for _, host := range shared(view) {
			if !inFolder(host, in.Folder) {
				continue
			}

			if len(out.Hosts) == maxAudit {
				out.Skipped++
				continue
			}

			accessOut, herr := server.readAccess(ctx, view, host)
			row := HostAccess{Host: host.Title(), Entries: accessOut.Entries}

			if herr != nil {
				row.Error = herr.Error()
			}

			out.Hosts = append(out.Hosts, row)
		}
	}

	server.record(toolAuditAccess, in.Folder, "", err)
	return nil, out, err
}

type GrantIn struct {
	Host         string              `json:"host" jsonschema:"id or label of a host from list_hosts"`
	Key          string              `json:"key,omitempty" jsonschema:"id or label of a key saved in Windgate"`
	PublicKey    string              `json:"publicKey,omitempty" jsonschema:"a public key in authorized_keys format, for keys not saved in Windgate"`
	Label        string              `json:"label,omitempty" jsonschema:"who or what the key belongs to, written as the line's comment"`
	Restrictions access.Restrictions `json:"restrictions,omitzero" jsonschema:"optional limits on what the key may do"`
}

type GrantOut struct {
	Host        string `json:"host"`
	Fingerprint string `json:"fingerprint"`
	Changed     bool   `json:"changed"`
	Line        string `json:"line"`
}

func (server *Server) grantKey(data vault.Data, in GrantIn) (ssh.PublicKey, string, error) {
	switch {
	case in.Key != "" && in.PublicKey != "":
		return nil, "", errOneKey
	case in.Key != "":
		key, err := findKey(data, in.Key)

		if err != nil {
			return nil, "", err
		}

		pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(key.Public))

		if err != nil {
			return nil, "", fmt.Errorf("the public half of %q can't be read", key.Label)
		}

		return pub, cmpOr(in.Label, key.Label), nil
	case in.PublicKey != "":
		pub, comment, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(in.PublicKey)))

		if err != nil {
			return nil, "", errors.New("publicKey isn't a valid SSH public key")
		}

		label := cmpOr(in.Label, comment)

		if strings.TrimSpace(label) == "" {
			return nil, "", errNoLabel
		}

		return pub, label, nil
	}

	return nil, "", errNoKey
}

func cmpOr(first, second string) string {
	if strings.TrimSpace(first) != "" {
		return first
	}

	return second
}

func (server *Server) grantAccess(ctx context.Context, _ *mcp.CallToolRequest, in GrantIn) (*mcp.CallToolResult, GrantOut, error) {
	out, err := server.doGrant(ctx, in)
	server.record(toolGrantAccess, in.Host, out.Fingerprint, err)
	return nil, out, err
}

func (server *Server) doGrant(ctx context.Context, in GrantIn) (GrantOut, error) {
	view, err := server.load(tierAccess)

	if err != nil {
		return GrantOut{}, err
	}

	host, err := findHost(view, in.Host)

	if err != nil {
		return GrantOut{}, err
	}

	pub, label, err := server.grantKey(view.Data(), in)

	if err != nil {
		return GrantOut{}, err
	}

	out := GrantOut{Host: host.Title(), Fingerprint: ssh.FingerprintSHA256(pub), Line: access.Line(pub, label, in.Restrictions)}

	if slices.Contains(protected(view, view.Data(), host), out.Fingerprint) {
		return out, errOwnKey
	}

	if err := in.Restrictions.Validate(server.now()); err != nil {
		return out, err
	}

	files, closer, err := view.Files(ctx, host)

	if err != nil {
		return out, err
	}

	defer closer.Close()
	current, err := files.Read()

	if err != nil {
		return out, err
	}

	next, changed, err := access.Grant(current, pub, label, in.Restrictions, server.now())

	if err != nil || !changed {
		return out, err
	}

	if err := files.Replace(current, next); err != nil {
		return out, err
	}

	out.Changed = true
	return out, nil
}

type RevokeIn struct {
	Host        string `json:"host" jsonschema:"id or label of a host from list_hosts"`
	Key         string `json:"key,omitempty" jsonschema:"id or label of a key saved in Windgate"`
	Fingerprint string `json:"fingerprint,omitempty" jsonschema:"SHA256 fingerprint of the key to remove, as shown by get_access"`
}

type RevokeOut struct {
	Host        string `json:"host"`
	Fingerprint string `json:"fingerprint"`
	Removed     int    `json:"removed"`
}

func protected(view View, data vault.Data, host vault.Host) []string {
	var out []string

	for _, candidate := range data.Hosts {
		if !sameLogin(candidate, host) {
			continue
		}

		if candidate.Auth == vault.AuthKey && candidate.KeyID != "" {
			if index := slices.IndexFunc(data.Keys, func(key vault.Key) bool { return key.ID == candidate.KeyID }); index >= 0 {
				out = append(out, fingerprint(data.Keys[index]))
			}
		}

		switch {
		case candidate.AgentKey != "":
			out = append(out, candidate.AgentKey)
		case candidate.Auth == vault.AuthAgent:
			out = append(out, view.AgentKeys(candidate)...)
		}
	}

	return out
}

func (server *Server) revokeAccess(ctx context.Context, _ *mcp.CallToolRequest, in RevokeIn) (*mcp.CallToolResult, RevokeOut, error) {
	out, err := server.doRevoke(ctx, in)
	server.record(toolRevokeAccess, in.Host, out.Fingerprint, err)
	return nil, out, err
}

func (server *Server) doRevoke(ctx context.Context, in RevokeIn) (RevokeOut, error) {
	view, err := server.load(tierAccess)

	if err != nil {
		return RevokeOut{}, err
	}

	host, err := findHost(view, in.Host)

	if err != nil {
		return RevokeOut{}, err
	}

	data := view.Data()
	fp := strings.TrimSpace(in.Fingerprint)

	switch {
	case in.Key != "" && fp != "":
		return RevokeOut{}, errOneKey
	case in.Key != "":
		key, err := findKey(data, in.Key)

		if err != nil {
			return RevokeOut{}, err
		}

		fp = fingerprint(key)
	case fp == "":
		return RevokeOut{}, errRevokeArg
	}

	out := RevokeOut{Host: host.Title(), Fingerprint: fp}

	if slices.Contains(protected(view, data, host), fp) {
		return out, errLockout
	}

	files, closer, err := view.Files(ctx, host)

	if err != nil {
		return out, err
	}

	defer closer.Close()
	current, err := files.Read()

	if err != nil {
		return out, err
	}

	next, removed := access.Revoke(current, fp)

	if removed == 0 {
		return out, nil
	}

	if err := files.Replace(current, next); err != nil {
		return out, err
	}

	out.Removed = removed
	return out, nil
}
