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

func (a *App) paneHost(p *Pane) (vault.Host, bool) {
	if p.origin.Host != nil {
		return *p.origin.Host, true
	}

	if p.origin.HostID == "" {
		return vault.Host{}, false
	}

	return a.vault.Host(p.origin.HostID)
}

func (a *App) tabProtected(t *Tab) bool {
	for _, p := range t.root.panes(nil) {
		if a.protected(p) {
			return true
		}
	}

	return false
}

func (a *App) guardPaste(p *Pane, text string) bool {
	lines := strings.Count(strings.TrimRight(text, "\r\n"), "\n") + 1

	protected := a.protected(p)

	if lines < 2 || (!protected && p.view.BracketedPaste()) {
		return false
	}

	title := p.sess.Title()

	if h, ok := a.paneHost(p); ok {
		title = h.Title()
	}
	preview := strings.Split(strings.TrimRight(text, "\r\n"), "\n")

	if len(preview) > pasteSample {
		preview = append(preview[:pasteSample], "…")
	}

	msg := fmt.Sprintf("Each line runs as soon as it arrives. You're about to paste %d lines:\n%s", lines, strings.Join(preview, "\n"))

	if protected {
		msg = fmt.Sprintf("%s is a protected host. You're about to paste %d lines:\n%s", title, lines, strings.Join(preview, "\n"))
	}

	a.Open(dialogs.NewConfirm(a.kit, "Paste into "+title+"?", msg, "Paste", func() {
		p.view.Paste(text)
		p.view.Focus()
	}))
	a.Invalidate()
	return true
}

func (a *App) protectedBorder(gtx C, p *Pane, size image.Point) {
	if !a.protected(p) {
		return
	}

	th := a.th()
	kit.Border(gtx, image.Rectangle{Max: size}.Inset(gtx.Dp(1)), gtx.Dp(th.RadiusSmall), float32(gtx.Dp(2)), kit.Fade(th.Danger, 0.8))
}

func (a *App) protectedLead(p *Pane) func(gtx C) D {
	if !a.protected(p) {
		return nil
	}

	h, _ := a.paneHost(p)
	th := a.th()

	return func(gtx C) D {
		return a.kit.Badge(gtx, "PROTECTED · "+h.Title(), th.Danger)
	}
}
