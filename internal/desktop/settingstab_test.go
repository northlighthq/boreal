package desktop

import (
	"path/filepath"
	"testing"

	gioapp "gioui.org/app"

	"github.com/northlighthq/windgate/internal/common/fonts"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/termview"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/settings"
)

func settingsOverTabs(t *testing.T) *App {
	t.Helper()
	root := t.TempDir()

	for _, name := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(name, root)
	}

	store, err := vault.OpenAt(filepath.Join(root, "vault.dat"))

	if err != nil {
		t.Fatal(err)
	}

	app := &App{vault: store, win: new(gioapp.Window)}
	app.shaper, app.face = fonts.Load()
	app.kit = kit.New(app.buildTheme(), app.shaper)
	app.ws.onShow = app.hideSettings
	app.ws.addTab(blankPane())
	app.ws.addTab(blankPane())
	app.settingsTab.page = settings.New(app)
	app.settingsTab.shown = true
	return app
}

func blankPane() *Pane {
	return &Pane{view: &termview.View{}}
}

func TestShowingATerminalLeavesSettings(t *testing.T) {
	cases := map[string]func(app *App){
		"home":       func(app *App) { app.ws.show(-1) },
		"next tab":   func(app *App) { app.ws.cycle(1) },
		"new tab":    func(app *App) { app.ws.addTab(blankPane()) },
		"split pane": func(app *App) { app.splitWith(blankPane(), true) },
	}

	for name, act := range cases {
		t.Run(name, func(t *testing.T) {
			app := settingsOverTabs(t)
			act(app)

			if app.showingSettings() {
				t.Fatal("settings still cover the terminal")
			}

			if app.settingsTab.page == nil {
				t.Fatal("the settings tab should stay open")
			}
		})
	}
}

func TestCloseShortcutClosesSettingsNotTheTerminalBelow(t *testing.T) {
	app := settingsOverTabs(t)
	app.closeCurrent()

	if !app.settingsTab.closing {
		t.Fatal("settings should be closing")
	}

	if app.ws.closingTabs() {
		t.Fatal("the hidden terminal must stay open")
	}
}
