package desktop

import (
	"fmt"
	"image"
	"io"
	"slices"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/termview"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

const (
	actionLog       = "log"
	actionBroadcast = "broadcast"
	actionCast      = "cast"
)

func (app *App) paneExtras(pane *Pane) []termview.Extra {
	log := termview.Extra{Action: actionLog, Item: kit.MenuItem{Label: "Log to file…", Icon: icons.File}}

	if pane.sess.Logging() {
		log.Item.Label = "Stop logging"
	}

	tab := app.ws.tabOf(pane)
	cast := termview.Extra{Action: actionBroadcast, Item: kit.MenuItem{Label: "Broadcast input to this tab", Icon: icons.ArrowsOutline}}

	switch {
	case tab != nil && tab.broadcast:
		cast.Item.Label = "Stop broadcasting"
		pick := termview.Extra{Action: actionCast, Item: kit.MenuItem{Label: "Leave out of broadcast", Icon: icons.ArrowsOutline}}

		if !pane.cast {
			pick.Item.Label = "Include in broadcast"
		}

		return []termview.Extra{log, pick, cast}
	case tab == nil || len(tab.root.panes(nil)) < 2:
		cast.Item.Disabled = true
	}

	return []termview.Extra{log, cast}
}

func (app *App) toggleLog(pane *Pane) {
	if pane.sess.Logging() {
		pane.sess.StopLog()
		app.toasts.Success("Logging stopped", pane.sess.Title())
		return
	}

	name := strings.Map(func(letter rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, letter) {
			return '-'
		}

		return letter
	}, pane.sess.Title())

	go func() {
		writer, err := app.explorer.CreateFile(fmt.Sprintf("%s %s.log", name, time.Now().Format("2006-01-02 1504")))

		if err != nil {
			return
		}

		pane.sess.StartLog(writer)
		app.toasts.Info("Logging "+pane.sess.Title(), "Everything this session prints is saved as plain text.")
		app.Invalidate()
	}()
}

func (workspace *workspace) tabOf(pane *Pane) *Tab {
	for _, tab := range workspace.tabs {
		for _, other := range tab.root.panes(nil) {
			if other == pane {
				return tab
			}
		}
	}

	return nil
}

func (app *App) toggleBroadcast(pane *Pane) {
	tab := app.ws.tabOf(pane)

	if tab == nil {
		return
	}

	tab.broadcast = !tab.broadcast

	if !tab.broadcast {
		for _, pane := range tab.root.panes(nil) {
			pane.sess.SetMirror(nil)
			pane.mirrored = false
			pane.cast = false
		}

		return
	}

	skipped := 0

	for _, pane := range tab.root.panes(nil) {
		pane.cast = !app.protected(pane)

		if !pane.cast {
			skipped++
		}
	}

	msg := "What you type goes to every pane in this tab. Click a pane's label to leave it out."

	switch {
	case skipped == 1:
		msg = "1 protected pane was left out because of its host tags. Click its label to include it anyway."
	case skipped > 1:
		msg = fmt.Sprintf("%d protected panes were left out because of their host tags. Click a label to include one anyway.", skipped)
	}

	app.toasts.Info("Broadcasting", msg)
	syncBroadcast(tab)
}

func (app *App) protected(pane *Pane) bool {
	host, ok := app.paneHost(pane)

	if !ok {
		return false
	}

	skip := strings.FieldsFunc(strings.ToLower(app.settings.BroadcastSkip), func(letter rune) bool { return letter == ',' || letter == ' ' })

	for _, tag := range host.Tags {
		if slices.Contains(skip, strings.ToLower(strings.TrimSpace(tag))) {
			return true
		}
	}

	return false
}

func (app *App) toggleActiveBroadcast() {
	tab := app.ws.current()

	if tab == nil || tab.active == nil {
		return
	}

	if !tab.broadcast && len(tab.root.panes(nil)) < 2 {
		app.toasts.Info("Nothing to broadcast to", "Split this tab first, then type into every pane at once.")
		return
	}

	app.toggleBroadcast(tab.active)
}

func (app *App) toggleCast(pane *Pane) {
	if tab := app.ws.tabOf(pane); tab == nil || !tab.broadcast {
		return
	}

	pane.cast = !pane.cast
}

func syncBroadcast(tab *Tab) {
	if !tab.broadcast {
		return
	}

	for _, pane := range tab.root.panes(nil) {
		if pane.mirrored {
			continue
		}

		pane.mirrored = true
		pane.sess.SetMirror(func(data []byte) {
			if !pane.cast {
				return
			}

			for _, other := range tab.root.panes(nil) {
				if other != pane && other.cast {
					other.sess.SendOnly(data)
				}
			}
		})
	}
}

func (app *App) broadcastMark(gtx Context, pane *Pane, size image.Point) {
	th := app.th()

	if pane.castLabel.Clicked(gtx) {
		app.toggleCast(pane)
	}

	label, tint := "Not receiving", th.TextMuted

	if app.protected(pane) {
		label = "Protected · not receiving"
	}

	if pane.cast {
		kit.Border(gtx, image.Rectangle{Max: size}.Inset(gtx.Dp(3)), gtx.Dp(th.RadiusSmall), float32(gtx.Dp(1.5)), kit.Fade(th.Danger, 0.7))
		label, tint = "Broadcasting", th.Danger
	}

	gtx.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	dims := pane.castLabel.Layout(gtx, func(gtx Context) Dimensions {
		return kit.Background(gtx, th.Background, th.RadiusSmall, func(gtx Context) Dimensions {
			return app.kit.Badge(gtx, label, tint)
		})
	})
	call := macro.Stop()

	pad := gtx.Dp(10)
	defer op.Offset(image.Pt(size.X-dims.Size.X-pad, pad)).Push(gtx.Ops).Pop()
	kit.Cursor(gtx, dims.Size, pointer.CursorPointer)
	call.Add(gtx.Ops)
}

const (
	maxServerCopy = 1 << 20
	clipPreview   = 60
)

type serverClip struct {
	from string
	text string
}

func (app *App) serverCopy(from string) func(string) {
	return func(text string) {
		if len(text) > maxServerCopy {
			return
		}

		select {
		case app.clips <- serverClip{from: from, text: text}:
			app.Invalidate()
		default:
		}
	}
}

func (app *App) applyServerCopies(gtx Context) {
	if serverClip := app.allowedClip; serverClip != nil {
		app.allowedClip = nil
		app.writeServerClip(gtx, *serverClip)
	}

	for {
		if app.settings.Clipboard == config.ClipboardAsk && app.modal != nil {
			return
		}

		select {
		case serverClip := <-app.clips:
			switch app.settings.Clipboard {
			case config.ClipboardBlock:
			case config.ClipboardAllow:
				app.writeServerClip(gtx, serverClip)
			default:
				app.askServerClip(serverClip)
				return
			}
		default:
			return
		}
	}
}

func (app *App) askServerClip(serverClip serverClip) {
	preview := strings.TrimSpace(strings.SplitN(serverClip.text, "\n", 2)[0])

	if letters := []rune(preview); len(letters) > clipPreview {
		preview = string(letters[:clipPreview]) + "…"
	}

	msg := fmt.Sprintf("A program in %s wants to copy %d characters to your clipboard: “%s”", serverClip.from, len([]rune(serverClip.text)), preview)
	app.Open(dialogs.NewConfirm(app.kit, "Allow clipboard access?", msg, "Copy", func() {
		app.allowedClip = &serverClip
		app.Invalidate()
	}))
}

func (app *App) writeServerClip(gtx Context, serverClip serverClip) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(serverClip.text))})
	app.toasts.Info("Copied from the server", fmt.Sprintf("A program in %s copied %d characters to your clipboard.", serverClip.from, len([]rune(serverClip.text))))
}
