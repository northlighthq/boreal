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

func fingerprint(k vault.Key) string {
	return sshx.Fingerprint(k.Public)
}

func (s *Server) listKeys(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, ListKeysOut, error) {
	out := ListKeysOut{Keys: []KeyOut{}}
	v, err := s.load(tierRead)

	if err == nil {
		for _, k := range v.Data().Keys {
			out.Keys = append(out.Keys, KeyOut{
				ID:          k.ID,
				Label:       k.Label,
				Type:        k.Type,
				Fingerprint: fingerprint(k),
				Passphrase:  k.Passphrase != "" || strings.Contains(k.Private, "ENCRYPTED"),
				Certificate: k.Certificate != "",
			})
		}
	}

	s.record(toolListKeys, "", "", err)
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

func findKey(d vault.Data, ref string) (vault.Key, error) {
	ref = strings.TrimSpace(ref)
	var found []vault.Key

	for _, k := range d.Keys {
		if k.ID == ref {
			return k, nil
		}

		if strings.EqualFold(k.Label, ref) {
			found = append(found, k)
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

func (s *Server) publicKey(_ context.Context, _ *mcp.CallToolRequest, in KeyIn) (*mcp.CallToolResult, PublicKeyOut, error) {
	var out PublicKeyOut
	v, err := s.load(tierRead)

	if err == nil {
		var k vault.Key

		if k, err = findKey(v.Data(), in.Key); err == nil {
			out = PublicKeyOut{Label: k.Label, Fingerprint: fingerprint(k), PublicKey: strings.TrimSpace(k.Public)}
		}
	}

	s.record(toolPublicKey, "", in.Key, err)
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

func (s *Server) listSnippets(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, ListSnippetsOut, error) {
	out := ListSnippetsOut{Snippets: []SnippetOut{}}
	v, err := s.load(tierRead)

	if err == nil {
		for _, sn := range v.Data().Snippets {
			out.Snippets = append(out.Snippets, SnippetOut{ID: sn.ID, Label: sn.Label, Command: sn.Command})
		}
	}

	s.record(toolListSnippets, "", "", err)
	return nil, out, err
}
