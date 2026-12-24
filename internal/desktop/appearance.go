package desktop

import (
	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/platform/backdrop"
)

func (app *App) SetTheme(name string) {
	app.settings.Theme = name
	app.kit.SetTheme(app.buildTheme())
	app.ws.applyTheme(app)
	config.Save(app.settings)
}

func (app *App) buildTheme() *theme.Theme {
	return app.PreviewTheme(app.settings)
}

func (app *App) PreviewTheme(preferences config.Settings) *theme.Theme {
	built := theme.Build(preferences.Theme, theme.Options{Accent: preferences.Accent, Density: preferences.Density, Corners: preferences.Corners, Terminal: preferences.TermScheme})

	if preferences.Backdrop != config.BackdropNone && backdrop.Supported() {
		built.Translucent(percent(preferences.FrameOpacity), percent(preferences.TermOpacity))
	}

	if preferences.TermImage != "" {
		built.TerminalVeil(percent(preferences.TermImageDim))
	}

	return built
}

func (app *App) applyBackdrop() {
	view, kind := app.view, app.settings.Backdrop

	if view == 0 || !backdrop.Supported() {
		return
	}

	go app.win.Run(func() { backdrop.Apply(view, kind) })
}

func percent(value int) float32 {
	return float32(min(max(value, config.MinOpacity), config.MaxOpacity)) / config.MaxOpacity
}

func (app *App) applySettings() {
	app.loadTermImage()

	if set, err := fonts.Glyphs(app.settings.TerminalFont); err == nil {
		app.glyphs = set
	}

	app.ws.applySettings(app)
	config.Save(app.settings)
}
