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

func (chrome *chrome) tooltip(app *App, gtx Context, anchor image.Point, label, shortcut string) {
	app.kit.Tooltip(gtx, anchor, label, shortcut, kit.TipRight)
}

func (chrome *chrome) buttonTip(app *App, gtx Context, clk *widget.Clickable, size image.Point, label, shortcut string, place kit.TipPlacement) {
	if clk.Hovered() {
		app.kit.Tooltip(gtx, size, label, shortcut, place)
	}
}
