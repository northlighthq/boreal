//go:build linux && !android

package desktop

import (
	gioapp "gioui.org/app"

	"github.com/northlighthq/windgate/internal/platform/dragdrop"
)

func (app *App) attachView(event gioapp.ViewEvent) {
	switch view := event.(type) {
	case gioapp.WaylandViewEvent:
		dragdrop.EnableWayland(view.Display, view.Surface, app.dropFiles, app.dragHover)
	case gioapp.X11ViewEvent:
		dragdrop.EnableX11(view.Window, app.dropFiles, app.dragHover)
	}
}

func (app *App) configured() {}
