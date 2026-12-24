package desktop

import (
	"image"

	"gioui.org/widget"
	"github.com/northlighthq/windgate/internal/common/kit"
)

const (
	toolShortcutCount = 6
	settingsShortcut  = "Ctrl+Alt+S"
)

func (c *chrome) tooltip(a *App, gtx C, anchor image.Point, label, shortcut string) {
	a.kit.Tooltip(gtx, anchor, label, shortcut, kit.TipRight)
}

func (c *chrome) buttonTip(a *App, gtx C, clk *widget.Clickable, size image.Point, label, shortcut string, place kit.TipPlacement) {
	if clk.Hovered() {
		a.kit.Tooltip(gtx, size, label, shortcut, place)
	}
}
