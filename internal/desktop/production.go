package desktop

import (
	"fmt"
	"image"
	"strings"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

const pasteSample = 3

func (app *App) paneHost(pane *Pane) (vault.Host, bool) {
	if pane.origin.Host != nil {
		return *pane.origin.Host, true
	}

	if pane.origin.HostID == "" {
		return vault.Host{}, false
	}

	return app.vault.Host(pane.origin.HostID)
}

func (app *App) tabProtected(tab *Tab) bool {
	for _, pane := range tab.root.panes(nil) {
		if app.protected(pane) {
			return true
		}
	}

	return false
}

func (app *App) guardPaste(pane *Pane, text string) bool {
	lines := strings.Count(strings.TrimRight(text, "\r\n"), "\n") + 1

	protected := app.protected(pane)

	if lines < 2 || (!protected && pane.view.BracketedPaste()) {
		return false
	}

	title := pane.sess.Title()

	if host, ok := app.paneHost(pane); ok {
		title = host.Title()
	}
	preview := strings.Split(strings.TrimRight(text, "\r\n"), "\n")

	if len(preview) > pasteSample {
		preview = append(preview[:pasteSample], "…")
	}

	msg := fmt.Sprintf("Each line runs as soon as it arrives. You're about to paste %d lines:\n%s", lines, strings.Join(preview, "\n"))

	if protected {
		msg = fmt.Sprintf("%s is a protected host. You're about to paste %d lines:\n%s", title, lines, strings.Join(preview, "\n"))
	}

	app.Open(dialogs.NewConfirm(app.kit, "Paste into "+title+"?", msg, "Paste", func() {
		pane.view.Paste(text)
		pane.view.Focus()
	}))
	app.Invalidate()
	return true
}

func (app *App) protectedBorder(gtx Context, pane *Pane, size image.Point) {
	if !app.protected(pane) {
		return
	}

	th := app.th()
	kit.Border(gtx, image.Rectangle{Max: size}.Inset(gtx.Dp(1)), gtx.Dp(th.RadiusSmall), float32(gtx.Dp(2)), kit.Fade(th.Danger, 0.8))
}

func (app *App) protectedLead(pane *Pane) func(gtx Context) Dimensions {
	if !app.protected(pane) {
		return nil
	}

	host, _ := app.paneHost(pane)
	th := app.th()

	return func(gtx Context) Dimensions {
		return app.kit.Badge(gtx, "PROTECTED · "+host.Title(), th.Danger)
	}
}
