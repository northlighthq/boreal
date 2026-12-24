//go:build !windows && !darwin && !(linux && !android)

package desktop

import gioapp "gioui.org/app"

func (app *App) attachView(ev gioapp.ViewEvent) {}

func (app *App) configured() {}
