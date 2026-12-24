package bridge

import (
	"encoding/json"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/windgatesh/vt"
	"github.com/windgatesh/vt/input"

	"github.com/windgatesh/windgate/internal/core/session"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	defaultCols  = 80
	defaultRows  = 24
	maxJumpDepth = 4
	maxWheel     = 10
	pastePreview = 4
	keepAlive    = 30 * time.Second
	resumeWindow = 45 * time.Second
)

const (
	modAlt  = 1
	modCtrl = 2
	modShft = 4
)

var stateNames = map[session.State]string{
	session.Connecting: "connecting",
	session.Connected:  "connected",
	session.Closed:     "closed",
	session.Failed:     "failed",
}

var keyNames = map[string]input.Key{
	"enter": input.KeyEnter, "tab": input.KeyTab, "backspace": input.KeyBackspace, "escape": input.KeyEscape,
	"up": input.KeyUp, "down": input.KeyDown, "right": input.KeyRight, "left": input.KeyLeft,
	"home": input.KeyHome, "end": input.KeyEnd, "pageUp": input.KeyPageUp, "pageDown": input.KeyPageDown,
	"insert": input.KeyInsert, "delete": input.KeyDelete,
	"f1": input.KeyF1, "f2": input.KeyF2, "f3": input.KeyF3, "f4": input.KeyF4, "f5": input.KeyF5, "f6": input.KeyF6,
	"f7": input.KeyF7, "f8": input.KeyF8, "f9": input.KeyF9, "f10": input.KeyF10, "f11": input.KeyF11, "f12": input.KeyF12,
}

type SessionView struct {
	ID      string    `json:"id"`
	HostID  string    `json:"hostId"`
	Title   string    `json:"title"`
	Detail  string    `json:"detail"`
	State   string    `json:"state"`
	Problem string    `json:"problem,omitempty"`
	Hint    string    `json:"hint,omitempty"`
	Step    string    `json:"step,omitempty"`
	Opened  time.Time `json:"opened"`
}

type entry struct {
	id      string
	sess    *session.Session
	opened  time.Time
	host    atomic.Pointer[vault.Host]
	dirty   atomic.Bool
	revive  atomic.Bool
	frame   vt.Frame
	encoded []byte
}

func (current *entry) view(hidden bool) SessionView {
	host := current.host.Load()
	state, err := current.sess.State()
	view := SessionView{
		ID:     current.id,
		HostID: host.ID,
		Title:  redact(host.Title(), hidden),
		Detail: redact(host.Target(), hidden),
		State:  stateNames[state],
		Opened: current.opened,
	}

	if err != nil {
		view.Problem, view.Hint = sshx.Explain(err, host.Port)
		view.Problem, view.Hint = redact(view.Problem, hidden), redact(view.Hint, hidden)
	}

	if steps := current.sess.Steps(); state == session.Connecting && len(steps) > 0 {
		view.Step = steps[len(steps)-1].Text
	}

	return view
}

func (current *entry) typed(data []byte) {
	current.revive.Store(false)
	current.sess.Send(data)
}

func (bridge *Bridge) redact(text string) string {
	bridge.mu.Lock()
	hidden := bridge.settings.HideAddresses
	bridge.mu.Unlock()

	return redact(text, hidden)
}

func (bridge *Bridge) openSession(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		HostID string `json:"hostId"`
		Cols   int    `json:"cols"`
		Rows   int    `json:"rows"`
	}](input)

	if err != nil {
		return nil, err
	}

	store, err := bridge.store()

	if err != nil {
		return nil, err
	}

	host, ok := store.Host(params.HostID)

	if !ok {
		return nil, errNoHost
	}

	current := bridge.start(store, host, orDefault(params.Cols, defaultCols), orDefault(params.Rows, defaultRows))
	go store.TouchHost(host.ID)
	bridge.changed()
	return identified{ID: current.id}, nil
}

func (bridge *Bridge) start(store *vault.Vault, host vault.Host, cols, rows int) *entry {
	current := &entry{id: vault.NewID(), opened: time.Now()}
	current.host.Store(&host)

	bridge.mu.Lock()
	scrollback := bridge.settings.Scrollback
	bridge.mu.Unlock()

	ready := make(chan struct{})
	done := func() <-chan struct{} {
		<-ready
		return current.sess.Done()
	}

	current.sess = session.New(session.Options{
		Kind:       session.SSH,
		Target:     target(store, host, 0),
		Vault:      store,
		Hooks:      bridge.hooks(done),
		Redact:     bridge.redact,
		KeepAlive:  keepAlive,
		Cols:       cols,
		Rows:       rows,
		Scrollback: scrollback,
		Title:      host.Title(),
		Quiet:      true,
		OnChange:   func() { go bridge.sessionChanged(ready, current) },
		OnOutput:   func() { bridge.output(current) },
		OnConnect:  func(client *sshx.Client) { go bridge.detectOS(store, host.ID, client) },
		Refresh: func() (sshx.Target, string, bool) {
			fresh, ok := store.Host(host.ID)

			if !ok {
				return sshx.Target{}, "", false
			}

			current.host.Store(&fresh)
			return target(store, fresh, 0), fresh.Title(), true
		},
	})
	close(ready)

	bridge.mu.Lock()
	bridge.sessions = append(bridge.sessions, current)
	bridge.mu.Unlock()
	return current
}

func (bridge *Bridge) sessionChanged(ready <-chan struct{}, current *entry) {
	<-ready
	state, _ := current.sess.State()

	if state == session.Connected {
		current.revive.Store(false)
	}

	if state == session.Closed && bridge.recovering() && current.revive.CompareAndSwap(true, false) {
		current.sess.Reconnect()
		return
	}

	bridge.emit(Event{Type: eventSession, ID: current.id})
	bridge.output(current)
}

func (bridge *Bridge) output(current *entry) {
	if current.dirty.CompareAndSwap(false, true) {
		bridge.emit(Event{Type: eventOutput, ID: current.id})
	}
}

func (bridge *Bridge) detectOS(store *vault.Vault, id string, client *sshx.Client) {
	name, err := sshx.DetectOS(client)

	if err != nil || name == "" {
		return
	}

	if store.SetHostOS(id, name) == nil {
		bridge.changed()
	}
}

func target(store *vault.Vault, host vault.Host, depth int) sshx.Target {
	result := sshx.Target{Host: host}

	if host.Auth == vault.AuthKey {
		if key, ok := store.Key(host.KeyID); ok {
			result.Key = &key
		}
	}

	if host.JumpID == "" || host.JumpID == host.ID || depth >= maxJumpDepth {
		return result
	}

	if jump, ok := store.Host(host.JumpID); ok {
		next := target(store, jump, depth+1)
		result.Jump = &next
	}

	return result
}

func (bridge *Bridge) find(id string) (*entry, error) {
	bridge.mu.Lock()
	defer bridge.mu.Unlock()

	index := slices.IndexFunc(bridge.sessions, func(current *entry) bool { return current.id == id })

	if index < 0 {
		return nil, errNoSession
	}

	return bridge.sessions[index], nil
}

func (bridge *Bridge) close(id string) {
	bridge.mu.Lock()
	index := slices.IndexFunc(bridge.sessions, func(current *entry) bool { return current.id == id })

	if index < 0 {
		bridge.mu.Unlock()
		return
	}

	current := bridge.sessions[index]
	bridge.sessions = slices.Delete(bridge.sessions, index, index+1)
	bridge.mu.Unlock()

	current.sess.Close()
	bridge.changed()
}

func (bridge *Bridge) refreshHosts() {
	store, err := bridge.store()

	if err != nil {
		return
	}

	bridge.mu.Lock()
	entries := slices.Clone(bridge.sessions)
	bridge.mu.Unlock()

	for _, current := range entries {
		host, ok := store.Host(current.host.Load().ID)

		if !ok {
			bridge.close(current.id)
			continue
		}

		current.host.Store(&host)
	}

	bridge.changed()
}

func (bridge *Bridge) closeSession(input json.RawMessage) (any, error) {
	params, err := decode[identified](input)

	if err != nil {
		return nil, err
	}

	bridge.close(params.ID)
	return nil, nil
}

func (bridge *Bridge) reconnect(input json.RawMessage) (any, error) {
	params, err := decode[identified](input)

	if err != nil {
		return nil, err
	}

	current, err := bridge.find(params.ID)

	if err != nil {
		return nil, err
	}

	current.sess.Reconnect()
	return nil, nil
}

func (bridge *Bridge) resize(input json.RawMessage) (any, error) {
	params, err := decode[struct {
		ID   string `json:"id"`
		Cols int    `json:"cols"`
		Rows int    `json:"rows"`
	}](input)

	if err != nil {
		return nil, err
	}

	current, err := bridge.find(params.ID)

	if err != nil {
		return nil, err
	}

	current.sess.Resize(max(params.Cols, 1), max(params.Rows, 1))
	bridge.output(current)
	return nil, nil
}

func (bridge *Bridge) background(json.RawMessage) (any, error) {
	bridge.mu.Lock()
	defer bridge.mu.Unlock()

	bridge.hiddenAt = bridge.now()

	for _, current := range bridge.sessions {
		state, _ := current.sess.State()
		current.revive.Store(state == session.Connected)
	}

	return nil, nil
}

func (bridge *Bridge) foreground(json.RawMessage) (any, error) {
	bridge.mu.Lock()
	now := bridge.now()
	away := now.Sub(bridge.hiddenAt)
	expired := !bridge.hiddenAt.IsZero() && bridge.settings.LockAfter > 0 && away >= time.Duration(bridge.settings.LockAfter)*time.Minute
	bridge.hiddenAt, bridge.resumed = time.Time{}, now
	store := bridge.vault
	entries := slices.Clone(bridge.sessions)
	bridge.mu.Unlock()

	if expired && store != nil && store.HasPassword() && !store.Locked() {
		if err := store.Lock(); err != nil {
			return nil, err
		}
	}

	bridge.changed()

	if store == nil || store.Locked() {
		return nil, nil
	}

	for _, current := range entries {
		if state, _ := current.sess.State(); state == session.Closed && current.revive.CompareAndSwap(true, false) {
			current.sess.Reconnect()
		}
	}

	return nil, nil
}

func (bridge *Bridge) recovering() bool {
	bridge.mu.Lock()
	defer bridge.mu.Unlock()

	if !bridge.hiddenAt.IsZero() || bridge.now().Sub(bridge.resumed) > resumeWindow {
		return false
	}

	return bridge.vault != nil && !bridge.vault.Locked()
}

func (bridge *Bridge) sendText(raw json.RawMessage) (any, error) {
	params, err := decode[struct {
		ID   string `json:"id"`
		Text string `json:"text"`
		Mods int    `json:"mods"`
	}](raw)

	if err != nil {
		return nil, err
	}

	current, err := bridge.find(params.ID)

	if err != nil {
		return nil, err
	}

	current.typed(encodeText(params.Text, params.Mods))
	return nil, nil
}

func encodeText(text string, mods int) []byte {
	text = strings.ReplaceAll(text, "\n", "\r")
	runes := []rune(text)

	if len(runes) == 0 || mods&(modCtrl|modAlt) == 0 {
		return []byte(text)
	}

	return append(input.EncodeRune(runes[0], modifiers(mods)), string(runes[1:])...)
}

func (bridge *Bridge) sendKey(raw json.RawMessage) (any, error) {
	params, err := decode[struct {
		ID   string `json:"id"`
		Key  string `json:"key"`
		Mods int    `json:"mods"`
	}](raw)

	if err != nil {
		return nil, err
	}

	current, err := bridge.find(params.ID)

	if err != nil {
		return nil, err
	}

	current.typed(input.EncodeKey(keyNames[params.Key], modifiers(params.Mods), current.sess.Terminal().Modes()))
	return nil, nil
}

func modifiers(mods int) input.Mod {
	var result input.Mod

	if mods&modAlt != 0 {
		result |= input.ModAlt
	}

	if mods&modCtrl != 0 {
		result |= input.ModCtrl
	}

	if mods&modShft != 0 {
		result |= input.ModShift
	}

	return result
}

func (bridge *Bridge) paste(raw json.RawMessage) (any, error) {
	params, err := decode[struct {
		ID    string `json:"id"`
		Text  string `json:"text"`
		Force bool   `json:"force"`
	}](raw)

	if err != nil {
		return nil, err
	}

	current, err := bridge.find(params.ID)

	if err != nil {
		return nil, err
	}

	modes := current.sess.Terminal().Modes()
	lines := strings.Split(strings.TrimRight(params.Text, "\r\n"), "\n")

	if len(lines) > 1 && !modes.BracketedPaste && !params.Force {
		return map[string]any{
			"lines":   len(lines),
			"preview": strings.Join(lines[:min(len(lines), pastePreview)], "\n"),
		}, nil
	}

	current.sess.Send(input.EncodePaste(params.Text, modes))
	return nil, nil
}

func (bridge *Bridge) runSnippet(raw json.RawMessage) (any, error) {
	params, err := decode[struct {
		ID        string `json:"id"`
		SnippetID string `json:"snippetId"`
	}](raw)

	if err != nil {
		return nil, err
	}

	store, err := bridge.store()

	if err != nil {
		return nil, err
	}

	current, err := bridge.find(params.ID)

	if err != nil {
		return nil, err
	}

	if snippet := findSnippet(store, params.SnippetID); snippet.Command != "" {
		current.sess.Send([]byte(strings.ReplaceAll(strings.ReplaceAll(snippet.Command, "\r\n", "\n"), "\n", "\r") + "\r"))
	}

	return nil, nil
}

func (bridge *Bridge) wheel(raw json.RawMessage) (any, error) {
	params, err := decode[struct {
		ID    string `json:"id"`
		Lines int    `json:"lines"`
		Col   int    `json:"col"`
		Row   int    `json:"row"`
	}](raw)

	if err != nil {
		return nil, err
	}

	current, err := bridge.find(params.ID)

	if err != nil {
		return nil, err
	}

	modes := current.sess.Terminal().Modes()
	button, key, count := input.MouseButton(input.MouseWheelDown), input.KeyDown, params.Lines

	if count < 0 {
		button, key, count = input.MouseWheelUp, input.KeyUp, -count
	}

	for range min(count, maxWheel) {
		if modes.Mouse != vt.MouseNone {
			current.sess.Send(input.EncodeMouse(button, input.MousePress, max(params.Col, 0), max(params.Row, 0), 0, modes))
			continue
		}

		current.sess.Send(input.EncodeKey(key, 0, modes))
	}

	return nil, nil
}

func (bridge *Bridge) copyText(raw json.RawMessage) (any, error) {
	params, err := decode[struct {
		ID       string `json:"id"`
		FromLine int    `json:"fromLine"`
		FromCol  int    `json:"fromCol"`
		ToLine   int    `json:"toLine"`
		ToCol    int    `json:"toCol"`
	}](raw)

	if err != nil {
		return nil, err
	}

	current, err := bridge.find(params.ID)

	if err != nil {
		return nil, err
	}

	first, last := vt.Pos{Line: params.FromLine, Col: params.FromCol}, vt.Pos{Line: params.ToLine, Col: params.ToCol}

	if last.Before(first) {
		first, last = last, first
	}

	lines := strings.Split(strings.ReplaceAll(current.sess.Terminal().TextRange(first, last), "\r\n", "\n"), "\n")

	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " \t\x00")
	}

	return map[string]string{"text": strings.TrimRight(strings.Join(lines, "\n"), "\n")}, nil
}

func orDefault(value, fallback int) int {
	if value > 0 {
		return value
	}

	return fallback
}
