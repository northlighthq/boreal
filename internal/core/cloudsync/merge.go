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

func (c Conflict) LocalDeleted() bool  { return c.Local == nil }
func (c Conflict) RemoteDeleted() bool { return c.Remote == nil }

type kind[T any] struct {
	name     string
	id       func(T) string
	title    func(T) string
	identity func(T) T
}

var (
	hostKind = kind[vault.Host]{name: KindHost, id: func(h vault.Host) string { return h.ID }, title: vault.Host.Title, identity: func(h vault.Host) vault.Host {
		h.LastUsed = time.Time{}
		return h
	}}
	keyKind       = kind[vault.Key]{name: KindKey, id: func(k vault.Key) string { return k.ID }, title: func(k vault.Key) string { return k.Label }}
	forwardKind   = kind[vault.Forward]{name: KindForward, id: func(f vault.Forward) string { return f.ID }, title: func(f vault.Forward) string { return f.Label }}
	snippetKind   = kind[vault.Snippet]{name: KindSnippet, id: func(s vault.Snippet) string { return s.ID }, title: func(s vault.Snippet) string { return s.Label }}
	triggerKind   = kind[vault.Trigger]{name: KindTrigger, id: func(t vault.Trigger) string { return t.ID }, title: func(t vault.Trigger) string { return t.Pattern }}
	knownHostKind = kind[vault.KnownHost]{name: KindKnownHost, id: func(k vault.KnownHost) string { return k.Host }, title: func(k vault.KnownHost) string { return k.Host }}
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

func mergeKind[T any](k kind[T], base, local, remote []T, device string, conflicts []Conflict) ([]T, []Conflict) {
	baseByID := index(k, base)
	remoteByID := index(k, remote)
	localByID := index(k, local)
	var merged []T

	for _, item := range local {
		id := k.id(item)
		remoteItem, inRemote := remoteByID[id]
		baseItem, inBase := baseByID[id]

		switch {
		case inRemote && k.same(item, remoteItem):
			merged = append(merged, item)
		case !inRemote && inBase && k.same(item, baseItem):
		case !inRemote && !inBase:
			merged = append(merged, item)
		case inRemote && inBase && k.same(item, baseItem):
			merged = append(merged, remoteItem)
		case inRemote && inBase && k.same(remoteItem, baseItem):
			merged = append(merged, item)
		default:
			merged = append(merged, item)
			conflicts = append(conflicts, k.conflict(id, &item, lookup(remoteByID, id), device))
		}
	}

	for _, item := range remote {
		id := k.id(item)

		if _, inLocal := localByID[id]; inLocal {
			continue
		}

		baseItem, inBase := baseByID[id]

		switch {
		case !inBase:
			merged = append(merged, item)
		case k.same(item, baseItem):
		default:
			conflicts = append(conflicts, k.conflict(id, nil, &item, device))
		}
	}

	return merged, conflicts
}

func (k kind[T]) same(left, right T) bool {
	if k.identity != nil {
		left, right = k.identity(left), k.identity(right)
	}

	leftJSON, _ := json.Marshal(left)
	rightJSON, _ := json.Marshal(right)
	return bytes.Equal(leftJSON, rightJSON)
}

func (k kind[T]) conflict(id string, local, remote *T, device string) Conflict {
	conflict := Conflict{Kind: k.name, ID: id, Device: device}

	if local != nil {
		conflict.Title = k.title(*local)
		conflict.Local, _ = json.Marshal(*local)
	}

	if remote != nil {
		conflict.Title = k.title(*remote)
		conflict.Remote, _ = json.Marshal(*remote)
	}

	return conflict
}

func apply[T any](k kind[T], items []T, id string, chosen json.RawMessage) ([]T, error) {
	position := slices.IndexFunc(items, func(item T) bool { return k.id(item) == id })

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

func index[T any](k kind[T], items []T) map[string]T {
	byID := make(map[string]T, len(items))

	for _, item := range items {
		byID[k.id(item)] = item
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
