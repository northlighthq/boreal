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

func entries(content []byte, d vault.Data) []AccessEntry {
	byFP := map[string]vault.Key{}

	for _, k := range d.Keys {
		if fp := fingerprint(k); fp != "" {
			byFP[fp] = k
		}
	}

	out := []AccessEntry{}

	for _, e := range access.Parse(content) {
		a := AccessEntry{Fingerprint: e.Fingerprint, Type: e.Type, Comment: e.Comment, Options: e.Options, Line: e.Line}

		if k, ok := byFP[e.Fingerprint]; ok {
			a.KeyID, a.KeyLabel = k.ID, k.Label
		}

		out = append(out, a)
	}

	return out
}

func (s *Server) readAccess(ctx context.Context, v View, h vault.Host) (AccessOut, error) {
	files, closer, err := v.Files(ctx, h)

	if err != nil {
		return AccessOut{}, err
	}

	defer closer.Close()
	content, err := files.Read()

	if err != nil {
		return AccessOut{}, err
	}

	return AccessOut{Host: h.Title(), Entries: entries(content, v.Data())}, nil
}

func (s *Server) getAccess(ctx context.Context, _ *mcp.CallToolRequest, in HostIn) (*mcp.CallToolResult, AccessOut, error) {
	var out AccessOut
	v, err := s.load(tierRead)

	if err == nil {
		var h vault.Host

		if h, err = findHost(v, in.Host); err == nil {
			out, err = s.readAccess(ctx, v, h)
		}
	}

	s.record(toolGetAccess, in.Host, "", err)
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

func (s *Server) auditAccess(ctx context.Context, _ *mcp.CallToolRequest, in AuditIn) (*mcp.CallToolResult, AuditOut, error) {
	out := AuditOut{Hosts: []HostAccess{}}
	v, err := s.load(tierRead)

	if err == nil {
		for _, h := range shared(v) {
			if !inFolder(h, in.Folder) {
				continue
			}

			if len(out.Hosts) == maxAudit {
				out.Skipped++
				continue
			}

			a, herr := s.readAccess(ctx, v, h)
			row := HostAccess{Host: h.Title(), Entries: a.Entries}

			if herr != nil {
				row.Error = herr.Error()
			}

			out.Hosts = append(out.Hosts, row)
		}
	}

	s.record(toolAuditAccess, in.Folder, "", err)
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

func (s *Server) grantKey(d vault.Data, in GrantIn) (ssh.PublicKey, string, error) {
	switch {
	case in.Key != "" && in.PublicKey != "":
		return nil, "", errOneKey
	case in.Key != "":
		k, err := findKey(d, in.Key)

		if err != nil {
			return nil, "", err
		}

		pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(k.Public))

		if err != nil {
			return nil, "", fmt.Errorf("the public half of %q can't be read", k.Label)
		}

		return pub, cmpOr(in.Label, k.Label), nil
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

func cmpOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}

	return b
}

func (s *Server) grantAccess(ctx context.Context, _ *mcp.CallToolRequest, in GrantIn) (*mcp.CallToolResult, GrantOut, error) {
	out, err := s.doGrant(ctx, in)
	s.record(toolGrantAccess, in.Host, out.Fingerprint, err)
	return nil, out, err
}

func (s *Server) doGrant(ctx context.Context, in GrantIn) (GrantOut, error) {
	v, err := s.load(tierAccess)

	if err != nil {
		return GrantOut{}, err
	}

	h, err := findHost(v, in.Host)

	if err != nil {
		return GrantOut{}, err
	}

	pub, label, err := s.grantKey(v.Data(), in)

	if err != nil {
		return GrantOut{}, err
	}

	out := GrantOut{Host: h.Title(), Fingerprint: ssh.FingerprintSHA256(pub), Line: access.Line(pub, label, in.Restrictions)}

	if slices.Contains(protected(v, v.Data(), h), out.Fingerprint) {
		return out, errOwnKey
	}

	if err := in.Restrictions.Validate(s.now()); err != nil {
		return out, err
	}

	files, closer, err := v.Files(ctx, h)

	if err != nil {
		return out, err
	}

	defer closer.Close()
	current, err := files.Read()

	if err != nil {
		return out, err
	}

	next, changed, err := access.Grant(current, pub, label, in.Restrictions, s.now())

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

func protected(v View, d vault.Data, h vault.Host) []string {
	var out []string

	for _, x := range d.Hosts {
		if !sameLogin(x, h) {
			continue
		}

		if x.Auth == vault.AuthKey && x.KeyID != "" {
			if i := slices.IndexFunc(d.Keys, func(k vault.Key) bool { return k.ID == x.KeyID }); i >= 0 {
				out = append(out, fingerprint(d.Keys[i]))
			}
		}

		switch {
		case x.AgentKey != "":
			out = append(out, x.AgentKey)
		case x.Auth == vault.AuthAgent:
			out = append(out, v.AgentKeys(x)...)
		}
	}

	return out
}

func (s *Server) revokeAccess(ctx context.Context, _ *mcp.CallToolRequest, in RevokeIn) (*mcp.CallToolResult, RevokeOut, error) {
	out, err := s.doRevoke(ctx, in)
	s.record(toolRevokeAccess, in.Host, out.Fingerprint, err)
	return nil, out, err
}

func (s *Server) doRevoke(ctx context.Context, in RevokeIn) (RevokeOut, error) {
	v, err := s.load(tierAccess)

	if err != nil {
		return RevokeOut{}, err
	}

	h, err := findHost(v, in.Host)

	if err != nil {
		return RevokeOut{}, err
	}

	d := v.Data()
	fp := strings.TrimSpace(in.Fingerprint)

	switch {
	case in.Key != "" && fp != "":
		return RevokeOut{}, errOneKey
	case in.Key != "":
		k, err := findKey(d, in.Key)

		if err != nil {
			return RevokeOut{}, err
		}

		fp = fingerprint(k)
	case fp == "":
		return RevokeOut{}, errRevokeArg
	}

	out := RevokeOut{Host: h.Title(), Fingerprint: fp}

	if slices.Contains(protected(v, d, h), fp) {
		return out, errLockout
	}

	files, closer, err := v.Files(ctx, h)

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
