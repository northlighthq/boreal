package mcp

import (
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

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
