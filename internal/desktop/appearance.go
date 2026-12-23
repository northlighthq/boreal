package desktop

import (
	"github.com/northlighthq/windgate/internal/common/fonts"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/platform/backdrop"
)

func (a *App) SetTheme(name string) {
	a.settings.Theme = name
	a.kit.SetTheme(a.buildTheme())
	a.ws.applyTheme(a)
	config.Save(a.settings)
}

func (a *App) buildTheme() *theme.Theme {
	return a.PreviewTheme(a.settings)
}

func (a *App) PreviewTheme(s config.Settings) *theme.Theme {
	built := theme.Build(s.Theme, theme.Options{Accent: s.Accent, Density: s.Density, Corners: s.Corners, Terminal: s.TermScheme})

	if s.Backdrop != config.BackdropNone && backdrop.Supported() {
		built.Translucent(percent(s.FrameOpacity), percent(s.TermOpacity))
	}

	if s.TermImage != "" {
		built.TerminalVeil(percent(s.TermImageDim))
	}

	return built
}

func (a *App) applyBackdrop() {
	view, kind := a.view, a.settings.Backdrop

	if view == 0 || !backdrop.Supported() {
		return
	}

	go a.win.Run(func() { backdrop.Apply(view, kind) })
}

func percent(value int) float32 {
	return float32(min(max(value, config.MinOpacity), config.MaxOpacity)) / config.MaxOpacity
}

func (a *App) applySettings() {
	a.loadTermImage()

	if g, err := fonts.Glyphs(a.settings.TerminalFont); err == nil {
		a.glyphs = g
	}

	a.ws.applySettings(a)
	config.Save(a.settings)
}
