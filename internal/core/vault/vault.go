package vault

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/northlighthq/windgate/internal/core/config"
)

const (
	FileName = "vault.dat"
	version  = 1
)

const (
	AuthPassword = "password"
	AuthKey      = "key"
	AuthAgent    = "agent"
)

const (
	ForwardLocal   = "local"
	ForwardRemote  = "remote"
	ForwardDynamic = "dynamic"
)

type Host struct {
	ID             string    `json:"id"`
	Label          string    `json:"label"`
	Address        string    `json:"address"`
	Port           int       `json:"port"`
	Username       string    `json:"username"`
	Auth           string    `json:"auth"`
	Password       string    `json:"password,omitempty"`
	KeyID          string    `json:"keyId,omitempty"`
	JumpID         string    `json:"jumpId,omitempty"`
	Group          string    `json:"group,omitempty"`
	Tags           []string  `json:"tags,omitempty"`
	Color          int       `json:"color"`
	Notes          string    `json:"notes,omitempty"`
	StartupCommand string    `json:"startupCommand,omitempty"`
	ForwardAgent   bool      `json:"forwardAgent,omitempty"`
	ProxyCommand   string    `json:"proxyCommand,omitempty"`
	IdentitiesOnly bool      `json:"identitiesOnly,omitempty"`
	Agent          string    `json:"agent,omitempty"`
	AgentKey       string    `json:"agentKey,omitempty"`
	Tmux           string    `json:"tmux,omitempty"`
	OS             string    `json:"os,omitempty"`
	SFTP           string    `json:"sftp,omitempty"`
	SFTPDir        string    `json:"sftpDir,omitempty"`
	Created        time.Time `json:"created"`
	LastUsed       time.Time `json:"lastUsed,omitzero"`
}

const (
	SFTPDefault = ""
	SFTPAlways  = "always"
	SFTPNever   = "never"
)

func (host Host) OpensSFTP(byDefault bool) bool {
	switch host.SFTP {
	case SFTPAlways:
		return true
	case SFTPNever:
		return false
	}

	return byDefault
}

func (host Host) Title() string {
	if host.Label != "" {
		return host.Label
	}

	return host.Address
}

func (host Host) Target() string {
	address := host.Address

	if host.Username != "" {
		address = host.Username + "@" + address
	}

	if host.Port != 0 && host.Port != 22 {
		address += ":" + itoa(host.Port)
	}

	return address
}

type Key struct {
	ID          string    `json:"id"`
	Label       string    `json:"label"`
	Type        string    `json:"type"`
	Private     string    `json:"private"`
	Public      string    `json:"public"`
	Passphrase  string    `json:"passphrase,omitempty"`
	Certificate string    `json:"certificate,omitempty"`
	Created     time.Time `json:"created"`
}

type Forward struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	HostID   string `json:"hostId"`
	Kind     string `json:"kind"`
	BindAddr string `json:"bindAddr"`
	BindPort int    `json:"bindPort"`
	DestHost string `json:"destHost,omitempty"`
	DestPort int    `json:"destPort,omitempty"`
	Profile  string `json:"profile,omitempty"`
	OnStart  bool   `json:"startOnConnect,omitempty"`
}

type Snippet struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Command  string `json:"command"`
	Shortcut string `json:"shortcut,omitempty"`
	Trigger  string `json:"trigger,omitempty"`
}

const (
	TriggerLocal   = "local"
	TriggerRed     = "red"
	TriggerYellow  = "yellow"
	TriggerGreen   = "green"
	TriggerBlue    = "blue"
	TriggerMagenta = "magenta"
	TriggerCyan    = "cyan"
)

var TriggerColors = []string{TriggerRed, TriggerYellow, TriggerGreen, TriggerBlue, TriggerMagenta, TriggerCyan}

type Trigger struct {
	ID      string `json:"id"`
	Pattern string `json:"pattern"`
	Color   string `json:"color,omitempty"`
	Notify  bool   `json:"notify,omitempty"`
	Sound   bool   `json:"sound,omitempty"`
	HostID  string `json:"hostId,omitempty"`
}

func (trigger Trigger) Compile() (*regexp.Regexp, error) {
	if strings.TrimSpace(trigger.Pattern) == "" {
		return nil, ErrEmptyPattern
	}

	return regexp.Compile("(?i)" + trigger.Pattern)
}

type KnownHost struct {
	Host        string    `json:"host"`
	KeyType     string    `json:"keyType"`
	Key         string    `json:"key"`
	Fingerprint string    `json:"fingerprint"`
	Added       time.Time `json:"added"`
}

type Data struct {
	Version    int         `json:"version"`
	Hosts      []Host      `json:"hosts"`
	Keys       []Key       `json:"keys"`
	Forwards   []Forward   `json:"forwards"`
	Snippets   []Snippet   `json:"snippets"`
	Triggers   []Trigger   `json:"triggers,omitempty"`
	KnownHosts []KnownHost `json:"knownHosts"`
	Folders    []string    `json:"folders,omitempty"`
	MCP        MCPPolicy   `json:"mcp,omitzero"`
	Sync       SyncState   `json:"sync,omitzero"`
}

type Vault struct {
	mu     sync.RWMutex
	path   string
	data   Data
	rev    uint64
	env    envelope
	key    []byte
	locked bool
}

var (
	ErrNotFound     = errors.New("vault: not found")
	ErrEmptyPattern = errors.New("vault: empty trigger pattern")
)

func Open() (*Vault, error) {
	dir, err := config.Dir()

	if err != nil {
		return nil, err
	}

	return OpenAt(filepath.Join(dir, FileName))
}

func (vault *Vault) Revision() uint64 {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	return vault.rev
}

func (vault *Vault) Snapshot() Data {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	return Data{
		Version:    vault.data.Version,
		Hosts:      slices.Clone(vault.data.Hosts),
		Keys:       slices.Clone(vault.data.Keys),
		Forwards:   slices.Clone(vault.data.Forwards),
		Snippets:   slices.Clone(vault.data.Snippets),
		Triggers:   slices.Clone(vault.data.Triggers),
		KnownHosts: slices.Clone(vault.data.KnownHosts),
		Folders:    slices.Clone(vault.data.Folders),
	}
}

func (vault *Vault) update(fn func(data *Data)) error {
	vault.mu.Lock()
	defer vault.mu.Unlock()

	if vault.locked {
		return ErrLocked
	}

	if vault.env.OS == nil && vault.env.Password == nil {
		return ErrNeedPassword
	}

	fn(&vault.data)
	vault.rev++
	return vault.save()
}

func NewID() string {
	var data [8]byte
	rand.Read(data[:])
	return hex.EncodeToString(data[:])
}

func (vault *Vault) Host(id string) (Host, bool) {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	for _, host := range vault.data.Hosts {
		if host.ID == id {
			return host, true
		}
	}

	return Host{}, false
}

func (vault *Vault) SaveHost(host Host) (Host, error) {
	if host.ID == "" {
		host.ID = NewID()
		host.Created = time.Now()
	}

	if host.Port == 0 {
		host.Port = 22
	}

	err := vault.update(func(data *Data) {
		data.Hosts = upsert(data.Hosts, host, func(host Host) string { return host.ID })
	})
	return host, err
}

func (vault *Vault) SetHostOS(id, os string) error {
	if host, ok := vault.Host(id); !ok || host.OS == os {
		return nil
	}

	return vault.update(func(data *Data) {
		for index := range data.Hosts {
			if data.Hosts[index].ID == id {
				data.Hosts[index].OS = os
			}
		}
	})
}

func (vault *Vault) DeleteHost(id string) error {
	return vault.update(func(data *Data) {
		data.Hosts = slices.DeleteFunc(data.Hosts, func(host Host) bool { return host.ID == id })
		data.Forwards = slices.DeleteFunc(data.Forwards, func(forward Forward) bool { return forward.HostID == id })

		for index := range data.Hosts {
			if data.Hosts[index].JumpID == id {
				data.Hosts[index].JumpID = ""
			}
		}
	})
}

func (vault *Vault) TouchHost(id string) error {
	return vault.update(func(data *Data) {
		for index := range data.Hosts {
			if data.Hosts[index].ID == id {
				data.Hosts[index].LastUsed = time.Now()
			}
		}
	})
}

func (vault *Vault) Key(id string) (Key, bool) {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	for _, key := range vault.data.Keys {
		if key.ID == id {
			return key, true
		}
	}

	return Key{}, false
}

func (vault *Vault) SaveKey(key Key) (Key, error) {
	if key.ID == "" {
		key.ID = NewID()
		key.Created = time.Now()
	}

	err := vault.update(func(data *Data) {
		data.Keys = upsert(data.Keys, key, func(key Key) string { return key.ID })
	})
	return key, err
}

func (vault *Vault) DeleteKey(id string) error {
	return vault.update(func(data *Data) {
		data.Keys = slices.DeleteFunc(data.Keys, func(key Key) bool { return key.ID == id })

		for index := range data.Hosts {
			if data.Hosts[index].KeyID == id {
				data.Hosts[index].KeyID = ""
				data.Hosts[index].Auth = AuthAgent
			}
		}
	})
}

func (vault *Vault) SaveForward(forward Forward) (Forward, error) {
	if forward.ID == "" {
		forward.ID = NewID()
	}

	err := vault.update(func(data *Data) {
		data.Forwards = upsert(data.Forwards, forward, func(forward Forward) string { return forward.ID })
	})
	return forward, err
}

func (vault *Vault) DeleteForward(id string) error {
	return vault.update(func(data *Data) {
		data.Forwards = slices.DeleteFunc(data.Forwards, func(forward Forward) bool { return forward.ID == id })
	})
}

func (vault *Vault) SaveSnippet(snippet Snippet) (Snippet, error) {
	if snippet.ID == "" {
		snippet.ID = NewID()
	}

	err := vault.update(func(data *Data) {
		data.Snippets = upsert(data.Snippets, snippet, func(snippet Snippet) string { return snippet.ID })
	})
	return snippet, err
}

func (vault *Vault) DeleteSnippet(id string) error {
	return vault.update(func(data *Data) {
		data.Snippets = slices.DeleteFunc(data.Snippets, func(snippet Snippet) bool { return snippet.ID == id })
	})
}

func (vault *Vault) SetTriggers(list []Trigger) error {
	list = slices.Clone(list)

	for index := range list {
		if list[index].ID == "" {
			list[index].ID = NewID()
		}
	}

	return vault.update(func(data *Data) {
		data.Triggers = list
	})
}

func (vault *Vault) KnownHost(host string) (KnownHost, bool) {
	vault.mu.RLock()
	defer vault.mu.RUnlock()

	for _, knownHost := range vault.data.KnownHosts {
		if knownHost.Host == host {
			return knownHost, true
		}
	}

	return KnownHost{}, false
}

func (vault *Vault) TrustHost(knownHost KnownHost) error {
	knownHost.Added = time.Now()
	return vault.update(func(data *Data) {
		data.KnownHosts = upsert(data.KnownHosts, knownHost, func(knownHost KnownHost) string { return knownHost.Host })
	})
}

func (vault *Vault) ForgetHost(host string) error {
	return vault.update(func(data *Data) {
		data.KnownHosts = slices.DeleteFunc(data.KnownHosts, func(knownHost KnownHost) bool { return knownHost.Host == host })
	})
}

func (data Data) Groups() []string {
	seen := map[string]struct{}{}
	var out []string

	for _, host := range data.Hosts {
		if _, ok := seen[host.Group]; ok || host.Group == "" {
			continue
		}

		seen[host.Group] = struct{}{}
		out = append(out, host.Group)
	}

	sort.Slice(out, func(index, next int) bool { return strings.ToLower(out[index]) < strings.ToLower(out[next]) })
	return out
}

func upsert[T any](list []T, item T, id func(T) string) []T {
	for index := range list {
		if id(list[index]) == id(item) {
			list[index] = item
			return list
		}
	}

	return append(list, item)
}

func itoa(count int) string {
	if count == 0 {
		return "0"
	}

	var data [20]byte
	index := len(data)
	neg := count < 0

	if neg {
		count = -count
	}

	for count > 0 {
		index--
		data[index] = byte('0' + count%10)
		count /= 10
	}

	if neg {
		index--
		data[index] = '-'
	}

	return string(data[index:])
}
