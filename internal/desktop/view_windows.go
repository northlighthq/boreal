package desktop

import (
	gioapp "gioui.org/app"

	"github.com/northlighthq/windgate/internal/platform/dragdrop"
	"github.com/northlighthq/windgate/internal/platform/extkeys"
)

func (app *App) attachView(ev gioapp.ViewEvent) {
	event, ok := ev.(gioapp.Win32ViewEvent)

	if !ok || event.HWND == 0 {
		return
	}

	hwnd := event.HWND
	app.view = hwnd
	go app.win.Run(func() {
		dragdrop.Enable(hwnd, app.dropFiles, app.dragHover)
		extkeys.Enable(hwnd, app.extKey)
	})
	app.applyBackdrop()
	app.applyAppIcon()
}

func (app *App) extKey(name string) {
	select {
	case app.extKeys <- name:
		app.Invalidate()
	default:
	}
}

func (app *App) configured() {}
