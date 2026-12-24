package desktop

import (
	"fmt"
	"sync"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/export"
)

type passphrases struct {
	mu    sync.Mutex
	known map[string]string
}

func (store *passphrases) get(id string) (string, bool) {
	store.mu.Lock()
	defer store.mu.Unlock()

	text, ok := store.known[id]
	return text, ok
}

func (store *passphrases) set(id, pass string) {
	store.mu.Lock()
	defer store.mu.Unlock()

	if store.known == nil {
		store.known = map[string]string{}
	}

	store.known[id] = pass
}

func (store *passphrases) clear() {
	store.mu.Lock()
	defer store.mu.Unlock()

	store.known = nil
}

func (app *App) keyPassphrase(key vault.Key, owner *int) (string, bool) {
	if pass, ok := app.passes.get(key.ID); ok && sshx.CheckPassphrase(key, pass) == nil {
		return pass, true
	}

	msg := fmt.Sprintf("The key “%s” is protected. Enter its passphrase.", key.Label)

	for {
		reply := app.ask(&prompt{kind: promptSecret, title: "Key passphrase", message: msg, offer: true, owner: owner})
		pass, remember, ok := reply.text, reply.remember, reply.ok

		if !ok {
			return "", false
		}

		if sshx.CheckPassphrase(key, pass) != nil {
			msg = fmt.Sprintf("That isn't the passphrase of “%s”. Try again.", key.Label)
			continue
		}

		if remember {
			key.Passphrase = pass
			app.vault.SaveKey(key)
		} else {
			app.passes.set(key.ID, pass)
		}

		return pass, true
	}
}

func (app *App) AskKeyPassphrase(message string) (string, bool, bool) {
	reply := app.ask(&prompt{kind: promptSecret, title: "Key passphrase", message: message, offer: true})
	return reply.text, reply.remember, reply.ok
}

func (app *App) RememberPassphrase(keyID, pass string) {
	app.passes.set(keyID, pass)
}

func (app *App) AskPassword(title, message string) (string, bool) {
	reply := app.ask(&prompt{kind: promptSecret, title: title, message: message})
	return reply.text, reply.ok
}

func (app *App) ExportData()      { app.Open(export.New(app)) }
func (app *App) ImportData()      { go export.Import(app) }
func (app *App) ExportSSHConfig() { go export.SSHConfig(app) }
