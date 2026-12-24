package mobile

import (
	gioapp "gioui.org/app"
	"gioui.org/io/event"

	"github.com/northlighthq/windgate/internal/platform/android"
)

func (app *App) platformEvent(received event.Event) {
	if value, ok := received.(gioapp.AndroidViewEvent); ok {
		app.view = value.View
		android.RegisterBack(value.View)
	}
}

func (app *App) keepSessions(count int) {
	if count == 0 {
		android.ReleaseSessions()
		return
	}

	if !app.asked {
		app.asked = true
		android.AskNotifications(app.view)
	}

	android.KeepSessions("Windgate", sessionsText(count))
}
