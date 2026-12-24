package bridge

import (
	"encoding/json"
	"errors"
	"image/color"
	"time"

	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/privacy"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/core/version"
)

const (
	statusOpen          = "open"
	statusLocked        = "locked"
	statusNeedsPassword = "needsPassword"
	statusUnreadable    = "unreadable"
)

type State struct {
	Status      string        `json:"status"`
	Problem     string        `json:"problem,omitempty"`
	Resettable  bool          `json:"resettable"`
	HasPassword bool          `json:"hasPassword"`
	Version     string        `json:"version"`
	Hosts       []HostView    `json:"hosts"`
	Keys        []KeyView     `json:"keys"`
	Snippets    []SnippetView `json:"snippets"`
	Folders     []string      `json:"folders"`
	Sessions    []SessionView `json:"sessions"`
	Settings    SettingsView  `json:"settings"`
}

type HostView struct {
	ID             string    `json:"id"`
	Label          string    `json:"label"`
	Title          string    `json:"title"`
	Detail         string    `json:"detail"`
	Address        string    `json:"address"`
	Port           int       `json:"port"`
	Username       string    `json:"username"`
	Auth           string    `json:"auth"`
	HasPassword    bool      `json:"hasPassword"`
	KeyID          string    `json:"keyId"`
	JumpID         string    `json:"jumpId"`
	Folder         string    `json:"folder"`
	Tags           []string  `json:"tags"`
	StartupCommand string    `json:"startupCommand"`
	OS             string    `json:"os"`
	LastUsed       time.Time `json:"lastUsed,omitzero"`
}

type KeyView struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	Type          string `json:"type"`
	Public        string `json:"public"`
	Fingerprint   string `json:"fingerprint"`
	HasPassphrase bool   `json:"hasPassphrase"`
}

type SnippetView struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Command string `json:"command"`
}

type SettingsView struct {
	FontSize      float32 `json:"fontSize"`
	CursorStyle   string  `json:"cursorStyle"`
	CursorBlink   bool    `json:"cursorBlink"`
	HideAddresses bool    `json:"hideAddresses"`
	LockAfter     int     `json:"lockAfterMinutes"`
}

type ThemeView struct {
	Name       string   `json:"name"`
	Label      string   `json:"label"`
	Dark       bool     `json:"dark"`
	Background uint32   `json:"background"`
	Foreground uint32   `json:"foreground"`
	Accent     uint32   `json:"accent"`
	ANSI       []uint32 `json:"ansi"`
}

func (bridge *Bridge) state(json.RawMessage) (any, error) {
	bridge.mu.Lock()
	store, openErr, settings := bridge.vault, bridge.openErr, bridge.settings
	entries := append([]*entry(nil), bridge.sessions...)
	bridge.mu.Unlock()

	state := State{
		Status:   statusOpen,
		Version:  version.Version,
		Hosts:    []HostView{},
		Keys:     []KeyView{},
		Snippets: []SnippetView{},
		Folders:  []string{},
		Sessions: []SessionView{},
		Settings: settingsView(settings),
	}

	if store == nil {
		state.Status, state.Problem = statusUnreadable, sentence(openErr)
		state.Resettable = errors.Is(openErr, vault.ErrNeedUnlock)
		return state, nil
	}

	state.HasPassword = store.HasPassword()

	if store.NeedsPassword() {
		state.Status = statusNeedsPassword
		return state, nil
	}

	if store.Locked() {
		state.Status = statusLocked
		return state, nil
	}

	fillState(&state, store.Snapshot(), settings.HideAddresses)

	for _, current := range entries {
		state.Sessions = append(state.Sessions, current.view(settings.HideAddresses))
	}

	return state, nil
}

func fillState(state *State, data vault.Data, hidden bool) {
	for _, host := range data.Hosts {
		state.Hosts = append(state.Hosts, hostView(host, hidden))
	}

	for _, key := range data.Keys {
		state.Keys = append(state.Keys, keyView(key))
	}

	for _, snippet := range data.Snippets {
		state.Snippets = append(state.Snippets, SnippetView{ID: snippet.ID, Label: snippet.Label, Command: snippet.Command})
	}

	state.Folders = append(state.Folders, data.AllFolders()...)
}

func hostView(host vault.Host, hidden bool) HostView {
	return HostView{
		ID:             host.ID,
		Label:          host.Label,
		Title:          redact(host.Title(), hidden),
		Detail:         redact(host.Target(), hidden),
		Address:        host.Address,
		Port:           host.Port,
		Username:       host.Username,
		Auth:           host.Auth,
		HasPassword:    host.Password != "",
		KeyID:          host.KeyID,
		JumpID:         host.JumpID,
		Folder:         host.Group,
		Tags:           append([]string{}, host.Tags...),
		StartupCommand: host.StartupCommand,
		OS:             host.OS,
		LastUsed:       host.LastUsed,
	}
}

func keyView(key vault.Key) KeyView {
	return KeyView{
		ID:            key.ID,
		Label:         key.Label,
		Type:          key.Type,
		Public:        key.Public,
		Fingerprint:   sshx.Fingerprint(key.Public),
		HasPassphrase: key.Passphrase != "",
	}
}

func settingsView(settings config.Settings) SettingsView {
	return SettingsView{
		FontSize:      settings.FontSize,
		CursorStyle:   settings.CursorStyle,
		CursorBlink:   settings.CursorBlink,
		HideAddresses: settings.HideAddresses,
		LockAfter:     settings.LockAfter,
	}
}

func redact(text string, hidden bool) string {
	if !hidden {
		return text
	}

	return privacy.RedactIPs(text)
}

func (bridge *Bridge) themes(json.RawMessage) (any, error) {
	views := make([]ThemeView, 0, len(theme.Names))

	for index, name := range theme.Names {
		colors := theme.Build(name, theme.Options{})
		view := ThemeView{
			Name:       name,
			Label:      theme.Labels[index],
			Dark:       colors.Dark,
			Background: pack(colors.Background),
			Foreground: pack(colors.Foreground),
			Accent:     pack(colors.Accent),
		}

		for _, ink := range colors.ANSI {
			view.ANSI = append(view.ANSI, pack(ink))
		}

		views = append(views, view)
	}

	return views, nil
}

func (bridge *Bridge) useTheme(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		Name string `json:"name"`
	}](input)

	if err != nil {
		return nil, err
	}

	colors := theme.Build(params.Name, theme.Options{})

	bridge.mu.Lock()
	bridge.colors = colors
	bridge.mu.Unlock()

	return nil, nil
}

func (bridge *Bridge) saveSettings(input json.RawMessage) (any, error) {
	view, err := decode[SettingsView](input)

	if err != nil {
		return nil, err
	}

	bridge.mu.Lock()
	bridge.settings.FontSize = view.FontSize
	bridge.settings.CursorStyle = view.CursorStyle
	bridge.settings.CursorBlink = view.CursorBlink
	bridge.settings.HideAddresses = view.HideAddresses
	bridge.settings.LockAfter = view.LockAfter
	settings := bridge.settings
	bridge.mu.Unlock()

	bridge.changed()
	return nil, config.Save(settings)
}

func pack(ink color.NRGBA) uint32 {
	return uint32(ink.R)<<24 | uint32(ink.G)<<16 | uint32(ink.B)<<8 | uint32(ink.A)
}
