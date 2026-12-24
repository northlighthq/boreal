package desktop

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/northlighthq/vt"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/termview"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/privacy"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/shell"
)

const maxJumpDepth = 5

func (app *App) DefaultProfile() shell.Profile {
	for _, profile := range app.profiles {
		if profile.ID == app.settings.Shell {
			return profile
		}
	}

	return app.profiles[0]
}

func (app *App) termSettings() termview.Settings {
	settings := app.settings
	style := vt.CursorBlock

	switch settings.CursorStyle {
	case config.CursorBar:
		style = vt.CursorBar
	case config.CursorUnderline:
		style = vt.CursorUnderline
	}

	return termview.Settings{
		TextSize:     unit.Sp(settings.FontSize),
		LineHeight:   settings.LineHeight,
		CursorStyle:  style,
		CursorBlink:  settings.CursorBlink,
		CopyOnSelect: settings.CopyOnSelect,
		Ligatures:    settings.Ligatures,
		Highlight:    settings.Highlight,
	}
}

func (app *App) newPane(sess *session.Session) *Pane {
	pane := &Pane{sess: sess, icon: icons.Terminal, color: app.th().TextMuted}
	pane.view = termview.New(sess, app.kit, app.glyphs, app.termSettings())
	pane.view.ConPTY = sess.Kind == session.Local && runtime.GOOS == "windows"
	pane.view.OnOpenURL = func(link string) {
		if !openURL(link) {
			app.toasts.Error("Link not opened", "Windgate only opens http and https links.")
		}
	}
	pane.view.OnAction = func(action string) { app.paneAction(pane, action) }
	pane.view.OnFocus = func() { app.focusPane(pane) }
	pane.view.Expand = func(word string) (string, bool) { return app.expandTrigger(pane, word) }
	pane.view.Extras = func() []termview.Extra { return app.paneExtras(pane) }
	pane.view.OnPaste = func(text string) bool { return app.guardPaste(pane, text) }
	app.applyTriggersTo(pane)
	return pane
}

func (app *App) paneAction(pane *Pane, action string) {
	app.focusPane(pane)

	switch action {
	case termview.ActionSplitRight:
		app.ws.split(app, true)
	case termview.ActionSplitDown:
		app.ws.split(app, false)
	case termview.ActionClosePane:
		app.ws.closePane(pane)
	case actionLog:
		app.toggleLog(pane)
	case actionBroadcast:
		app.toggleBroadcast(pane)
	case actionCast:
		app.toggleCast(pane)
	}
}

func (app *App) focusPane(pane *Pane) {
	for index, tab := range app.ws.tabs {
		if leaf, _ := tab.root.find(pane, nil); leaf != nil {
			tab.active = pane
			app.ws.active = index
			return
		}
	}
}

func (app *App) newLocalPane(pr shell.Profile) *Pane {
	return app.newLocalPaneIn(pr, "")
}

func (app *App) newLocalPaneIn(pr shell.Profile, dir string) *Pane {
	shownAt := new(atomic.Uint64)
	sess := session.New(session.Options{
		Kind:        session.Local,
		Command:     pr.Command,
		Dir:         dir,
		Cols:        120,
		Rows:        32,
		Scrollback:  app.settings.Scrollback,
		Title:       pr.Name,
		OnChange:    app.Invalidate,
		OnOutput:    app.redrawOnOutput(shownAt),
		OnClipboard: app.serverCopy(pr.Name),
	})
	pane := app.newPane(sess)
	pane.shownAt = shownAt
	pane.origin = origin{Profile: pr.ID, Command: pr.Command, Title: pr.Name}
	return pane
}

func (app *App) NewLocalTab(pr shell.Profile) {
	app.ws.addTab(app.newLocalPane(pr))
}

func (app *App) newSSHPane(host vault.Host) *Pane {
	return app.newSSHPaneIn(host, "")
}

func (app *App) newSSHPaneIn(host vault.Host, dir string) *Pane {
	go app.vault.TouchHost(host.ID)
	asker := new(int)
	shownAt := new(atomic.Uint64)

	sess := session.New(session.Options{
		Kind:        session.SSH,
		OnClipboard: app.serverCopy(host.Title()),
		Target:      app.target(host, 0),
		Vault:       app.vault,
		Hooks:       app.hooksFor(asker),
		Redact: func(text string) string {
			if redactor := app.redactor(); redactor != nil {
				return redactor(text)
			}

			return text
		},
		KeepAlive:  time.Duration(app.keepAlive.Load()) * time.Second,
		Cols:       120,
		Rows:       32,
		Scrollback: app.settings.Scrollback,
		Title:      host.Title(),
		OnChange:   app.Invalidate,
		OnOutput:   app.redrawOnOutput(shownAt),
		OnConnect: func(client *sshx.Client) {
			app.autoTunnels(host.ID, client)
			go app.detectOS(host.ID, client)
		},
		Dir: dir,
	})

	pane := app.newPane(sess)
	pane.asker = asker
	pane.shownAt = shownAt
	pane.icon = icons.Server
	pane.color = app.th().TextMuted
	pane.origin = origin{HostID: host.ID}

	if host.ID == "" {
		quick := host
		quick.Password = ""
		pane.origin = origin{Host: &quick}
	}

	return pane
}

func (app *App) detectOS(hostID string, client *sshx.Client) {
	if hostID == "" {
		return
	}

	name, err := sshx.DetectOS(client)

	if err != nil || name == "" {
		return
	}

	if app.vault.SetHostOS(hostID, name) == nil {
		app.Invalidate()
	}
}

func (app *App) Connect(host vault.Host) {
	app.ws.addTab(app.newSSHPane(host))
	app.sftpOnConnect(host)
}

func (app *App) sftpOnConnect(host vault.Host) {
	if host.OpensSFTP(app.settings.SFTPOnConnect) {
		app.tools.show(app, app.tools.sftp)
	}
}

func (app *App) target(host vault.Host, depth int) sshx.Target {
	target := sshx.Target{Host: host}

	if host.Auth == vault.AuthKey && host.KeyID != "" {
		if stored, ok := app.vault.Key(host.KeyID); ok {
			target.Key = &stored
		}
	}

	if host.JumpID != "" && host.JumpID != host.ID && depth < maxJumpDepth {
		if jump, ok := app.vault.Host(host.JumpID); ok {
			jt := app.target(jump, depth+1)
			target.Jump = &jt
		}
	}

	return target
}

func (app *App) hooks() sshx.Hooks {
	return app.hooksFor(nil)
}

func (app *App) hooksFor(owner *int) sshx.Hooks {
	return sshx.Hooks{
		ConfirmHostKey: func(info sshx.HostKeyInfo) bool {
			reply := app.ask(&prompt{kind: promptHostKey, hostKey: info, owner: owner})
			return reply.ok
		},
		AskPassword: func(msg string) (string, bool) {
			reply := app.ask(&prompt{kind: promptSecret, message: msg, owner: owner})
			return reply.text, reply.ok
		},
		KeyPassphrase: func(stored vault.Key) (string, bool) { return app.keyPassphrase(stored, owner) },
		KnownHosts:    sshx.SystemHosts{Read: app.settings.SystemKnownHosts, Write: app.settings.WriteKnownHosts},
	}
}

const (
	promptSecret = iota
	promptHostKey
	promptTrustHosts
	promptChoice
)

const trustHostsShown = 6

type promptReply struct {
	ok       bool
	text     string
	remember bool
	action   int
}

type prompt struct {
	app     *App
	kind    int
	title   string
	message string
	offer   bool
	keep    widget.Bool
	hostKey sshx.HostKeyInfo
	hosts   []vault.KnownHost
	choice  base.Choice
	actions []widget.Clickable
	reply   chan promptReply
	owner   *int

	dlg     kit.Dialog
	editor  widget.Editor
	ok      widget.Clickable
	cancel  widget.Clickable
	focused bool
}

type promptQueue struct {
	mu    sync.Mutex
	items []*prompt
}

func (queue *promptQueue) push(prompt *prompt) {
	queue.mu.Lock()
	queue.items = append(queue.items, prompt)
	queue.mu.Unlock()
}

func (queue *promptQueue) peek() *prompt {
	return queue.find(nil)
}

func (queue *promptQueue) find(owner *int) *prompt {
	queue.mu.Lock()
	defer queue.mu.Unlock()

	for _, it := range queue.items {
		if it.owner == owner {
			return it
		}
	}

	return nil
}

func (queue *promptQueue) pop(prompt *prompt) {
	queue.mu.Lock()
	defer queue.mu.Unlock()

	for index, it := range queue.items {
		if it == prompt {
			queue.items = append(queue.items[:index], queue.items[index+1:]...)
			return
		}
	}
}

func (app *App) ask(prompt *prompt) promptReply {
	prompt.app = app
	prompt.reply = make(chan promptReply, 1)
	prompt.editor.SingleLine = true
	prompt.editor.Submit = true
	prompt.editor.Mask = '•'

	app.prompts.push(prompt)
	app.Invalidate()
	return <-prompt.reply
}

func (prompt *prompt) answer(app *App, reply promptReply) bool {
	app.prompts.pop(prompt)
	prompt.reply <- reply
	return true
}

func (prompt *prompt) Layout(gtx Context) bool {
	if prompt.handle(gtx) {
		return true
	}

	return prompt.app.kit.Dialog(gtx, &prompt.dlg, prompt.opts(gtx)) && prompt.answer(prompt.app, promptReply{})
}

func (prompt *prompt) handle(gtx Context) bool {
	app := prompt.app

	if prompt.ok.Clicked(gtx) {
		return prompt.answer(app, promptReply{ok: true, text: prompt.editor.Text(), remember: prompt.keep.Value})
	}

	if prompt.cancel.Clicked(gtx) {
		return prompt.answer(app, promptReply{})
	}

	for index := range prompt.actions {
		if prompt.actions[index].Clicked(gtx) {
			return prompt.answer(app, promptReply{ok: true, action: index, remember: prompt.keep.Value})
		}
	}

	for {
		ev, ok := prompt.editor.Update(gtx)

		if !ok {
			break
		}

		if _, ok := ev.(widget.SubmitEvent); ok {
			return prompt.answer(app, promptReply{ok: true, text: prompt.editor.Text(), remember: prompt.keep.Value})
		}
	}

	if prompt.kind == promptSecret && !prompt.focused {
		gtx.Execute(key.FocusCmd{Tag: &prompt.editor})
		prompt.focused = true
	}

	return false
}

func (prompt *prompt) opts(gtx Context) kit.DialogOpts {
	app := prompt.app
	ui := app.kit
	th := app.th()
	opts := kit.DialogOpts{Width: 460}

	switch prompt.kind {
	case promptSecret:
		opts.Title = "Authentication"

		if prompt.title != "" {
			opts.Title = prompt.title
		}

		opts.Body = func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return ui.Text(gtx, prompt.message) }),
				layout.Rigid(kit.Gap(10)),
				layout.Rigid(func(gtx Context) Dimensions {
					hint := "Password"

					if prompt.offer {
						hint = "Passphrase"
					}

					return ui.Field(gtx, &prompt.editor, kit.FieldOpts{Icon: icons.Lock, Hint: hint})
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					if !prompt.offer {
						return Dimensions{}
					}

					return layout.Inset{Top: 10}.Layout(gtx, func(gtx Context) Dimensions { return ui.Checkbox(gtx, &prompt.keep, "Remember it in the vault") })
				}),
			)
		}
		opts.Footer = kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &prompt.cancel, kit.Ghost, nil, "Cancel") },
			func(gtx Context) Dimensions { return ui.Button(gtx, &prompt.ok, kit.Primary, nil, "OK") },
		)

	case promptHostKey:
		info := prompt.hostKey
		opts.Title = "Verify server"

		if info.Changed {
			opts.Title = "The server key has changed!"
		}

		opts.Body = func(gtx Context) Dimensions {
			msg := fmt.Sprintf("This is your first connection to %s. Check that the fingerprint matches the server's.", info.Host)

			if info.Changed {
				msg = fmt.Sprintf("The key for %s doesn't match the saved one. The server may have been reinstalled, or this could be a man-in-the-middle attack.", info.Host)
			}

			rows := []layout.FlexChild{
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{MaxLines: 4}, msg)
				}),
				layout.Rigid(kit.Gap(12)),
				layout.Rigid(func(gtx Context) Dimensions { return ui.Small(gtx, info.KeyType) }),
				layout.Rigid(kit.Gap(4)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.CodeBox(gtx, info.Fingerprint, th.Text)
				}),
			}

			if info.Changed {
				rows = append(rows,
					layout.Rigid(kit.Gap(10)),
					layout.Rigid(func(gtx Context) Dimensions { return ui.Small(gtx, "Previous fingerprint") }),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.CodeBox(gtx, info.OldFingerprint, th.Danger)
					}),
				)
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}
		kind, label := kit.Primary, "Trust and connect"

		if info.Changed {
			kind, label = kit.Danger, "Replace key"
		}

		opts.Footer = kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &prompt.cancel, kit.Ghost, nil, "Cancel") },
			func(gtx Context) Dimensions { return ui.Button(gtx, &prompt.ok, kind, icons.Shield, label) },
		)

	case promptTrustHosts:
		opts.Title = "Trust these servers?"
		opts.Width = 520
		opts.Body = func(gtx Context) Dimensions { return prompt.trustHostsBody(gtx) }
		opts.Footer = kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &prompt.cancel, kit.Ghost, nil, "Skip them") },
			func(gtx Context) Dimensions {
				return ui.Button(gtx, &prompt.ok, kit.Primary, icons.Shield, "Trust these servers")
			},
		)

	case promptChoice:
		opts.Title = prompt.choice.Title
		opts.Body = func(gtx Context) Dimensions { return prompt.choiceBody(gtx) }
		opts.Footer = kit.Buttons(prompt.choiceButtons()...)
	}

	return opts
}

func (prompt *prompt) choiceBody(gtx Context) Dimensions {
	ui := prompt.app.kit

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Color: ui.Th.TextMuted, MaxLines: 6}, prompt.choice.Message)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if prompt.choice.All == "" {
				return Dimensions{}
			}

			return layout.Inset{Top: 14}.Layout(gtx, func(gtx Context) Dimensions { return ui.Checkbox(gtx, &prompt.keep, prompt.choice.All) })
		}),
	)
}

func (prompt *prompt) choiceButtons() []kit.Widget {
	out := make([]kit.Widget, len(prompt.choice.Actions))

	for index, action := range prompt.choice.Actions {
		kind := kit.Secondary

		if action.Danger {
			kind = kit.Danger
		}

		if index == 0 {
			kind = kit.Ghost
		}

		out[index] = func(gtx Context) Dimensions {
			return prompt.app.kit.Button(gtx, &prompt.actions[index], kind, nil, action.Label)
		}
	}

	return out
}

func (prompt *prompt) trustHostsBody(gtx Context) Dimensions {
	ui := prompt.app.kit
	th := prompt.app.th()
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{MaxLines: 5}, fmt.Sprintf("The file trusts %d servers you have never connected to. Trust them only if the file is yours. If you skip them, Windgate shows each fingerprint to check on your first connection.", len(prompt.hosts)))
		}),
		layout.Rigid(kit.Gap(12)),
	}

	for index, host := range prompt.hosts {
		if index == trustHostsShown {
			rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
				return ui.Small(gtx, fmt.Sprintf("and %d more", len(prompt.hosts)-trustHostsShown))
			}))
			break
		}

		rows = append(rows,
			layout.Rigid(func(gtx Context) Dimensions { return ui.Small(gtx, host.Host+" · "+host.KeyType) }),
			layout.Rigid(kit.Gap(4)),
			layout.Rigid(func(gtx Context) Dimensions { return ui.CodeBox(gtx, host.Fingerprint, th.Text) }),
			layout.Rigid(kit.Gap(10)),
		)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (app *App) AskChoice(choice base.Choice) (action int, all, ok bool) {
	reply := app.ask(&prompt{kind: promptChoice, choice: choice, actions: make([]widget.Clickable, len(choice.Actions))})
	return reply.action, reply.remember, reply.ok
}

func (app *App) AskTrustHosts(hosts []vault.KnownHost) bool {
	return app.ask(&prompt{kind: promptTrustHosts, hosts: hosts}).ok
}

func (app *App) redactor() func(string) string {
	if !app.hideAddrs.Load() {
		return nil
	}

	return privacy.RedactIPs
}
