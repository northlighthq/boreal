package desktop

import (
	gioapp "gioui.org/app"

	"github.com/northlighthq/windgate/internal/platform/dragdrop"
	"github.com/northlighthq/windgate/internal/platform/titlebar"
)

const trafficLightsX = 20

func (app *App) attachView(ev gioapp.ViewEvent) {
	if event, ok := ev.(gioapp.AppKitViewEvent); ok {
		app.view = event.View
		app.configured()
		dragdrop.Enable(app.view, app.dropFiles, app.dragHover)
	}
}

func (app *App) configured() {
	titlebar.Attach(app.view, trafficLightsX, float32(headerHeight-tabHeight/2), float32(headerHeight))
}
