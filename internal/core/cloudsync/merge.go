package cloudsync

import (
	"bytes"
	"encoding/json"
	"slices"
	"time"

	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	KindHost      = "host"
	KindKey       = "key"
	KindForward   = "forward"
	KindSnippet   = "snippet"
	KindTrigger   = "trigger"
	KindKnownHost = "knownHost"
)

type Conflict struct {
	Kind   string
	ID     string
	Title  string
	Device string
	Local  json.RawMessage
	Remote json.RawMessage
}

func (conflict Conflict) LocalDeleted() bool  { return conflict.Local == nil }
func (conflict Conflict) RemoteDeleted() bool { return conflict.Remote == nil }

type kind[T any] struct {
	name     string
	id       func(T) string
	title    func(T) string
	identity func(T) T
}

var (
	hostKind = kind[vault.Host]{name: KindHost, id: func(host vault.Host) string { return host.ID }, title: vault.Host.Title, identity: func(host vault.Host) vault.Host {
		host.LastUsed = time.Time{}
		return host
	}}
	keyKind       = kind[vault.Key]{name: KindKey, id: func(key vault.Key) string { return key.ID }, title: func(key vault.Key) string { return key.Label }}
	forwardKind   = kind[vault.Forward]{name: KindForward, id: func(forward vault.Forward) string { return forward.ID }, title: func(forward vault.Forward) string { return forward.Label }}
	snippetKind   = kind[vault.Snippet]{name: KindSnippet, id: func(snippet vault.Snippet) string { return snippet.ID }, title: func(snippet vault.Snippet) string { return snippet.Label }}
	triggerKind   = kind[vault.Trigger]{name: KindTrigger, id: func(trigger vault.Trigger) string { return trigger.ID }, title: func(trigger vault.Trigger) string { return trigger.Pattern }}
	knownHostKind = kind[vault.KnownHost]{name: KindKnownHost, id: func(knownHost vault.KnownHost) string { return knownHost.Host }, title: func(knownHost vault.KnownHost) string { return knownHost.Host }}
)

func Merge(base, local, remote vault.Data, device string) (vault.Data, []Conflict) {
	merged := local
	var conflicts []Conflict

	merged.Hosts, conflicts = mergeKind(hostKind, base.Hosts, local.Hosts, remote.Hosts, device, conflicts)
	merged.Keys, conflicts = mergeKind(keyKind, base.Keys, local.Keys, remote.Keys, device, conflicts)
	merged.Forwards, conflicts = mergeKind(forwardKind, base.Forwards, local.Forwards, remote.Forwards, device, conflicts)
	merged.Snippets, conflicts = mergeKind(snippetKind, base.Snippets, local.Snippets, remote.Snippets, device, conflicts)
	merged.Triggers, conflicts = mergeKind(triggerKind, base.Triggers, local.Triggers, remote.Triggers, device, conflicts)
	merged.KnownHosts, conflicts = mergeKind(knownHostKind, base.KnownHosts, local.KnownHosts, remote.KnownHosts, device, conflicts)
	merged.Folders = mergeSet(base.Folders, local.Folders, remote.Folders)
	merged.Hosts = keepLatestUse(merged.Hosts, local.Hosts, remote.Hosts)

	return merged, conflicts
}

func Resolve(data vault.Data, conflict Conflict, useRemote bool) (vault.Data, error) {
	chosen := conflict.Local

	if useRemote {
		chosen = conflict.Remote
	}

	var err error

	switch conflict.Kind {
	case KindHost:
		data.Hosts, err = apply(hostKind, data.Hosts, conflict.ID, chosen)
	case KindKey:
		data.Keys, err = apply(keyKind, data.Keys, conflict.ID, chosen)
	case KindForward:
		data.Forwards, err = apply(forwardKind, data.Forwards, conflict.ID, chosen)
	case KindSnippet:
		data.Snippets, err = apply(snippetKind, data.Snippets, conflict.ID, chosen)
	case KindTrigger:
		data.Triggers, err = apply(triggerKind, data.Triggers, conflict.ID, chosen)
	case KindKnownHost:
		data.KnownHosts, err = apply(knownHostKind, data.KnownHosts, conflict.ID, chosen)
	}

	return data, err
}

func mergeKind[T any](kind kind[T], base, local, remote []T, device string, conflicts []Conflict) ([]T, []Conflict) {
	baseByID := index(kind, base)
	remoteByID := index(kind, remote)
	localByID := index(kind, local)
	var merged []T

	for _, item := range local {
		id := kind.id(item)
		remoteItem, inRemote := remoteByID[id]
		baseItem, inBase := baseByID[id]

		switch {
		case inRemote && kind.same(item, remoteItem):
			merged = append(merged, item)
		case !inRemote && inBase && kind.same(item, baseItem):
		case !inRemote && !inBase:
			merged = append(merged, item)
		case inRemote && inBase && kind.same(item, baseItem):
			merged = append(merged, remoteItem)
		case inRemote && inBase && kind.same(remoteItem, baseItem):
			merged = append(merged, item)
		default:
			merged = append(merged, item)
			conflicts = append(conflicts, kind.conflict(id, &item, lookup(remoteByID, id), device))
		}
	}

	for _, item := range remote {
		id := kind.id(item)

		if _, inLocal := localByID[id]; inLocal {
			continue
		}

		baseItem, inBase := baseByID[id]

		switch {
		case !inBase:
			merged = append(merged, item)
		case kind.same(item, baseItem):
		default:
			conflicts = append(conflicts, kind.conflict(id, nil, &item, device))
		}
	}

	return merged, conflicts
}

func (kind kind[T]) same(left, right T) bool {
	if kind.identity != nil {
		left, right = kind.identity(left), kind.identity(right)
	}

	leftJSON, _ := json.Marshal(left)
	rightJSON, _ := json.Marshal(right)
	return bytes.Equal(leftJSON, rightJSON)
}

func (kind kind[T]) conflict(id string, local, remote *T, device string) Conflict {
	conflict := Conflict{Kind: kind.name, ID: id, Device: device}

	if local != nil {
		conflict.Title = kind.title(*local)
		conflict.Local, _ = json.Marshal(*local)
	}

	if remote != nil {
		conflict.Title = kind.title(*remote)
		conflict.Remote, _ = json.Marshal(*remote)
	}

	return conflict
}

func apply[T any](kind kind[T], items []T, id string, chosen json.RawMessage) ([]T, error) {
	position := slices.IndexFunc(items, func(item T) bool { return kind.id(item) == id })

	if chosen == nil {
		if position < 0 {
			return items, nil
		}

		return slices.Delete(items, position, position+1), nil
	}

	var item T

	if err := json.Unmarshal(chosen, &item); err != nil {
		return items, err
	}

	if position < 0 {
		return append(items, item), nil
	}

	items[position] = item
	return items, nil
}

func index[T any](kind kind[T], items []T) map[string]T {
	byID := make(map[string]T, len(items))

	for _, item := range items {
		byID[kind.id(item)] = item
	}

	return byID
}

func lookup[T any](byID map[string]T, id string) *T {
	item, found := byID[id]

	if !found {
		return nil
	}

	return &item
}

func mergeSet(base, local, remote []string) []string {
	var merged []string

	for _, entry := range local {
		if slices.Contains(remote, entry) || !slices.Contains(base, entry) {
			merged = append(merged, entry)
		}
	}

	for _, entry := range remote {
		if !slices.Contains(local, entry) && !slices.Contains(base, entry) {
			merged = append(merged, entry)
		}
	}

	return merged
}

func keepLatestUse(merged, local, remote []vault.Host) []vault.Host {
	latest := make(map[string]time.Time, len(local)+len(remote))

	for _, host := range slices.Concat(local, remote) {
		if host.LastUsed.After(latest[host.ID]) {
			latest[host.ID] = host.LastUsed
		}
	}

	for position := range merged {
		merged[position].LastUsed = latest[merged[position].ID]
	}

	return merged
}
