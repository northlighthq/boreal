package mobile

import (
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/termview"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/mobile/ui"
)

const pastePreview = 4

type reply struct {
	ok   bool
	text string
}

func (app *App) hooks() sshx.Hooks {
	return sshx.Hooks{
		ConfirmHostKey: app.confirmHostKey,
		AskPassword: func(prompt string) (string, bool) {
			return app.askSecret("Password", prompt, "Password")
		},
		KeyPassphrase: func(stored vault.Key) (string, bool) {
			return app.askSecret("Key passphrase", "Enter the passphrase for "+stored.Label+".", "Passphrase")
		},
	}
}

func (app *App) confirmHostKey(info sshx.HostKeyInfo) bool {
	dialog := &ui.Dialog{
		Title:   "Trust " + info.Host + "?",
		Message: "This is the first time you connect to this server. Check that its fingerprint matches before you continue.",
		Detail:  info.KeyType + "\n" + info.Fingerprint,
		Confirm: "Trust and connect",
		Cancel:  "Cancel",
	}

	if info.Changed {
		dialog.Title = "The server key changed"
		dialog.Message = "The key of " + info.Host + " isn't the one Windgate saved. Someone could be intercepting the connection. Only continue if you know the server was reinstalled."
		dialog.Detail = "Before: " + info.OldFingerprint + "\nNow: " + info.Fingerprint
		dialog.Confirm = "Trust the new key"
		dialog.Danger = true
	}

	return app.wait(dialog).ok
}

func (app *App) askSecret(title, message, hint string) (string, bool) {
	ed := new(widget.Editor)
	ui.SetupField(ed, key.HintPassword, true)

	reply := app.wait(&ui.Dialog{
		Title:   title,
		Message: message,
		Field:   ed,
		Hint:    hint,
		Confirm: "Continue",
		Cancel:  "Cancel",
	})

	return reply.text, reply.ok
}

func (app *App) wait(dialog *ui.Dialog) reply {
	ch := make(chan reply, 1)
	dialog.Reply = func(ok bool, text string) { ch <- reply{ok: ok, text: text} }
	app.Ask(dialog)
	return <-ch
}

func (app *App) guardPaste(view *termview.View, title, text string) bool {
	trimmed := strings.TrimRight(text, "\r\n")
	lines := strings.Count(trimmed, "\n") + 1

	if lines < 2 || view.BracketedPaste() {
		return false
	}

	preview := strings.Split(trimmed, "\n")

	if len(preview) > pastePreview {
		preview = append(preview[:pastePreview], "…")
	}

	app.Ask(&ui.Dialog{
		Title:   "Paste " + strconv.Itoa(lines) + " lines?",
		Message: "Each line runs on " + title + " as soon as it arrives.",
		Detail:  strings.Join(preview, "\n"),
		Confirm: "Paste",
		Cancel:  "Cancel",
		Reply: func(ok bool, _ string) {
			if ok {
				view.Paste(text)
			}
		},
	})

	return true
}
