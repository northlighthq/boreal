package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	eventChanged = "changed"
	eventSession = "session"
	eventOutput  = "output"
	eventPrompt  = "prompt"
	eventNotice  = "notice"
)

var (
	errUnknownMethod = errors.New("bridge: unknown method")
	errNoVault       = errors.New("the vault isn't open")
	errNoSession     = errors.New("the session is closed")
	errNoHost        = errors.New("the host no longer exists")
)

type Event struct {
	Type    string  `json:"type"`
	ID      string  `json:"id,omitempty"`
	Title   string  `json:"title,omitempty"`
	Message string  `json:"message,omitempty"`
	Prompt  *Prompt `json:"prompt,omitempty"`
}

type Bridge struct {
	emit func(Event)

	mu       sync.Mutex
	vault    *vault.Vault
	openErr  error
	settings config.Settings
	colors   *theme.Theme
	night    *theme.Theme
	sessions []*entry
	prompts  map[string]chan answer
	hiddenAt time.Time
	resumed  time.Time
	now      func() time.Time
}

type method func(bridge *Bridge, input json.RawMessage) (any, error)

var methods = map[string]method{
	"state":             (*Bridge).state,
	"themes":            (*Bridge).themes,
	"theme.use":         (*Bridge).useTheme,
	"settings.save":     (*Bridge).saveSettings,
	"app.background":    (*Bridge).background,
	"app.foreground":    (*Bridge).foreground,
	"vault.retry":       (*Bridge).retryVault,
	"vault.reset":       (*Bridge).resetVault,
	"vault.unlock":      (*Bridge).unlock,
	"vault.lock":        (*Bridge).lock,
	"vault.password":    (*Bridge).setPassword,
	"host.save":         (*Bridge).saveHost,
	"host.delete":       (*Bridge).deleteHost,
	"key.generate":      (*Bridge).generateKey,
	"key.import":        (*Bridge).importKey,
	"key.delete":        (*Bridge).deleteKey,
	"snippet.save":      (*Bridge).saveSnippet,
	"snippet.delete":    (*Bridge).deleteSnippet,
	"prompt.answer":     (*Bridge).answerPrompt,
	"session.open":      (*Bridge).openSession,
	"session.close":     (*Bridge).closeSession,
	"session.reconnect": (*Bridge).reconnect,
	"session.resize":    (*Bridge).resize,
	"session.text":      (*Bridge).sendText,
	"session.key":       (*Bridge).sendKey,
	"session.paste":     (*Bridge).paste,
	"session.snippet":   (*Bridge).runSnippet,
	"session.wheel":     (*Bridge).wheel,
	"session.copy":      (*Bridge).copyText,
}

func New(emit func(Event)) *Bridge {
	bridge := &Bridge{
		emit:     emit,
		settings: config.Load(),
		colors:   theme.Build(theme.Midnight, theme.Options{}),
		night:    theme.Build(theme.Midnight, theme.Options{}),
		prompts:  map[string]chan answer{},
		now:      wallClock,
	}

	bridge.vault, bridge.openErr = vault.Open()
	return bridge
}

func (bridge *Bridge) Call(name string, input []byte) []byte {
	result, err := bridge.call(name, input)

	if err != nil {
		return encode(map[string]string{"error": sentence(err)})
	}

	return encode(map[string]any{"result": result})
}

func (bridge *Bridge) call(name string, input []byte) (any, error) {
	run, ok := methods[name]

	if !ok {
		return nil, fmt.Errorf("%w: %s", errUnknownMethod, name)
	}

	return run(bridge, input)
}

func (bridge *Bridge) store() (*vault.Vault, error) {
	bridge.mu.Lock()
	defer bridge.mu.Unlock()

	if bridge.vault == nil {
		return nil, errNoVault
	}

	return bridge.vault, nil
}

func (bridge *Bridge) changed() {
	bridge.emit(Event{Type: eventChanged})
}

func (bridge *Bridge) notice(title string, err error) {
	bridge.emit(Event{Type: eventNotice, Title: title, Message: sentence(err)})
}

func decode[T any](input json.RawMessage) (T, error) {
	var value T

	if err := json.Unmarshal(input, &value); err != nil {
		return value, fmt.Errorf("bridge: decode: %w", err)
	}

	return value, nil
}

func encode(value any) []byte {
	data, err := json.Marshal(value)

	if err != nil {
		return []byte(`{"error":"Windgate couldn't read its own data."}`)
	}

	return data
}

func wallClock() time.Time {
	return time.Now().Round(0)
}

func sentence(err error) string {
	text := strings.TrimPrefix(strings.TrimSpace(err.Error()), "vault: ")

	if text == "" {
		return text
	}

	letter, size := utf8.DecodeRuneInString(text)
	text = string(unicode.ToUpper(letter)) + text[size:]

	if strings.ContainsAny(text[len(text)-1:], ".?!") {
		return text
	}

	return text + "."
}
