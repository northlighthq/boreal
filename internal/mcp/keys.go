package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
)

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
