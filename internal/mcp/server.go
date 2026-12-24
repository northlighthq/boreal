package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/crypto/ssh"

	"github.com/northlighthq/windgate/internal/core/access"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/core/version"
)

const (
	serverName   = "windgate"
	maxAudit     = 25
	defaultPort  = 22
	settingsPath = "Windgate › Settings › MCP"

	toolListHosts    = "list_hosts"
	toolListKeys     = "list_keys"
	toolPublicKey    = "get_public_key"
	toolListSnippets = "list_snippets"
	toolGetAccess    = "get_access"
	toolAuditAccess  = "audit_access"
	toolGrantAccess  = "grant_access"
	toolRevokeAccess = "revoke_access"
)

var (
	errOff       = errors.New("MCP is turned off. It can only be turned on in " + settingsPath)
	errNoRead    = errors.New("reading hosts and keys isn't allowed. It can be allowed in " + settingsPath)
	errNoAccess  = errors.New("changing which keys can sign in isn't allowed. It can be allowed in " + settingsPath)
	errNoScope   = errors.New("no hosts are shared over MCP. Choose them in " + settingsPath)
	errOneKey    = errors.New("give either key (a key saved in Windgate) or publicKey, not both")
	errNoKey     = errors.New("give key (a key saved in Windgate) or publicKey")
	errLockout   = errors.New("this is the key Windgate signs in to this host with. Revoking it would lock Windgate out, so change the host's key in Windgate first")
	errOwnKey    = errors.New("this is the key Windgate signs in to this host with. Changing its restrictions could lock Windgate out, so change it on the server instead")
	errNoLabel   = errors.New("give a label for this public key, like the person or machine it belongs to")
	errRevokeArg = errors.New("give key (a key saved in Windgate) or fingerprint")
)

type Server struct {
	backend Backend
	log     Recorder
	now     func() time.Time
	tun     tunnels
}

func New(backend Backend, log Recorder) *Server {
	return &Server{backend: backend, log: log, now: time.Now, tun: tunnels{minute: time.Minute, recheck: tunnelRecheck, quit: make(chan struct{})}}
}

type tier int

const (
	tierRead tier = iota
	tierAccess
	tierExecute
	tierFiles
	tierWriteFiles
	tierTunnels
)

func (server *Server) load(tier tier) (View, error) {
	view, err := server.backend()

	if err != nil {
		return nil, err
	}

	policy := view.Policy()

	switch {
	case !policy.Enabled:
		return nil, errOff
	case !policy.Read:
		return nil, errNoRead
	case tier == tierAccess && !policy.Access:
		return nil, errNoAccess
	case tier == tierExecute && !policy.Execute:
		return nil, errNoExecute
	case (tier == tierFiles || tier == tierWriteFiles) && !policy.Files:
		return nil, errNoFiles
	case tier == tierWriteFiles && !policy.WriteFiles:
		return nil, errNoWrite
	case tier == tierTunnels && !policy.Tunnels:
		return nil, errNoTunnels
	case !policy.Scoped():
		return nil, errNoScope
	}

	return view, nil
}

func (server *Server) record(tool, host, key string, err error) {
	record := Record{Time: server.now(), Tool: tool, Host: host, Key: key, Outcome: OutcomeOK}

	if err != nil {
		record.Outcome, record.Error = OutcomeFail, err.Error()
	}

	server.log.Record(record)
}

func (server *Server) MCP() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: serverName, Version: version.Version}, nil)
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	closed := false
	destructive := true

	mcp.AddTool(srv, &mcp.Tool{Name: toolListHosts, Description: "List the SSH hosts saved in Windgate that are shared over MCP. Passwords, proxy commands and startup commands are never included.", Annotations: readOnly}, server.listHosts)
	mcp.AddTool(srv, &mcp.Tool{Name: toolListKeys, Description: "List the SSH keys saved in Windgate: label, type and fingerprint. Private keys and passphrases are never included.", Annotations: readOnly}, server.listKeys)
	mcp.AddTool(srv, &mcp.Tool{Name: toolPublicKey, Description: "Get the public key of a key saved in Windgate, in authorized_keys format.", Annotations: readOnly}, server.publicKey)
	mcp.AddTool(srv, &mcp.Tool{Name: toolListSnippets, Description: "List the command snippets saved in Windgate.", Annotations: readOnly}, server.listSnippets)
	mcp.AddTool(srv, &mcp.Tool{Name: toolGetAccess, Description: "Connect to a host and list the keys in its ~/.ssh/authorized_keys, with their restrictions and the Windgate key each one matches.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed}}, server.getAccess)
	mcp.AddTool(srv, &mcp.Tool{Name: toolAuditAccess, Description: fmt.Sprintf("List the authorized keys of every shared host, or of one folder, in one call. Checks at most %d hosts.", maxAudit), Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed}}, server.auditAccess)
	mcp.AddTool(srv, &mcp.Tool{Name: toolGrantAccess, Description: "Let a key sign in to a host by adding it to the host's ~/.ssh/authorized_keys, optionally restricted by source address, a single command, an expiry date or no forwarding. If the key is already there its restrictions are replaced. Windgate backs up the file first.", Annotations: &mcp.ToolAnnotations{IdempotentHint: true, DestructiveHint: &destructive, OpenWorldHint: &closed}}, server.grantAccess)
	mcp.AddTool(srv, &mcp.Tool{Name: toolRevokeAccess, Description: "Stop a key from signing in to a host by removing it from the host's ~/.ssh/authorized_keys. Refuses to remove the key Windgate itself signs in with. Windgate backs up the file first.", Annotations: &mcp.ToolAnnotations{IdempotentHint: true, DestructiveHint: &destructive, OpenWorldHint: &closed}}, server.revokeAccess)

	server.addExec(srv)
	server.addFiles(srv)
	server.addTunnels(srv)
	return srv
}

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

type KeyOut struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
	Passphrase  bool   `json:"passphrase"`
	Certificate bool   `json:"certificate"`
}

type ListKeysOut struct {
	Keys []KeyOut `json:"keys"`
}

func fingerprint(key vault.Key) string {
	return sshx.Fingerprint(key.Public)
}

func (server *Server) listKeys(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, ListKeysOut, error) {
	out := ListKeysOut{Keys: []KeyOut{}}
	view, err := server.load(tierRead)

	if err == nil {
		for _, key := range view.Data().Keys {
			out.Keys = append(out.Keys, KeyOut{
				ID:          key.ID,
				Label:       key.Label,
				Type:        key.Type,
				Fingerprint: fingerprint(key),
				Passphrase:  key.Passphrase != "" || strings.Contains(key.Private, "ENCRYPTED"),
				Certificate: key.Certificate != "",
			})
		}
	}

	server.record(toolListKeys, "", "", err)
	return nil, out, err
}

type KeyIn struct {
	Key string `json:"key" jsonschema:"id or label of a key saved in Windgate"`
}

type PublicKeyOut struct {
	Label       string `json:"label"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"publicKey"`
}

func findKey(data vault.Data, ref string) (vault.Key, error) {
	ref = strings.TrimSpace(ref)
	var found []vault.Key

	for _, key := range data.Keys {
		if key.ID == ref {
			return key, nil
		}

		if strings.EqualFold(key.Label, ref) {
			found = append(found, key)
		}
	}

	switch len(found) {
	case 0:
		return vault.Key{}, fmt.Errorf("there's no key %q in Windgate", ref)
	case 1:
		return found[0], nil
	}

	return vault.Key{}, fmt.Errorf("several keys are called %q; use the id from list_keys", ref)
}

func (server *Server) publicKey(_ context.Context, _ *mcp.CallToolRequest, in KeyIn) (*mcp.CallToolResult, PublicKeyOut, error) {
	var out PublicKeyOut
	view, err := server.load(tierRead)

	if err == nil {
		var key vault.Key

		if key, err = findKey(view.Data(), in.Key); err == nil {
			out = PublicKeyOut{Label: key.Label, Fingerprint: fingerprint(key), PublicKey: strings.TrimSpace(key.Public)}
		}
	}

	server.record(toolPublicKey, "", in.Key, err)
	return nil, out, err
}

type SnippetOut struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Command string `json:"command"`
}

type ListSnippetsOut struct {
	Snippets []SnippetOut `json:"snippets"`
}

func (server *Server) listSnippets(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, ListSnippetsOut, error) {
	out := ListSnippetsOut{Snippets: []SnippetOut{}}
	view, err := server.load(tierRead)

	if err == nil {
		for _, sn := range view.Data().Snippets {
			out.Snippets = append(out.Snippets, SnippetOut{ID: sn.ID, Label: sn.Label, Command: sn.Command})
		}
	}

	server.record(toolListSnippets, "", "", err)
	return nil, out, err
}

type HostIn struct {
	Host string `json:"host" jsonschema:"id or label of a host from list_hosts"`
}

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

func portOf(host vault.Host) int {
	if host.Port <= 0 {
		return defaultPort
	}

	return host.Port
}

func sameLogin(first, second vault.Host) bool {
	return first.ID == second.ID || strings.EqualFold(first.Address, second.Address) && portOf(first) == portOf(second) && first.Username == second.Username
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
