//go:build !android

package mobile

import "gioui.org/io/event"

func (app *App) platformEvent(received event.Event) {}

func (app *App) keepSessions(count int) {}
