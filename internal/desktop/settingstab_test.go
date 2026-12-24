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

	v, err := vault.OpenAt(filepath.Join(root, "vault.dat"))

	if err != nil {
		t.Fatal(err)
	}

	a := &App{vault: v, win: new(gioapp.Window)}
	a.shaper, a.face = fonts.Load()
	a.kit = kit.New(a.buildTheme(), a.shaper)
	a.ws.onShow = a.hideSettings
	a.ws.addTab(blankPane())
	a.ws.addTab(blankPane())
	a.settingsTab.page = settings.New(a)
	a.settingsTab.shown = true
	return a
}

func blankPane() *Pane {
	return &Pane{view: &termview.View{}}
}

func TestShowingATerminalLeavesSettings(t *testing.T) {
	cases := map[string]func(a *App){
		"home":       func(a *App) { a.ws.show(-1) },
		"next tab":   func(a *App) { a.ws.cycle(1) },
		"new tab":    func(a *App) { a.ws.addTab(blankPane()) },
		"split pane": func(a *App) { a.splitWith(blankPane(), true) },
	}

	for name, act := range cases {
		t.Run(name, func(t *testing.T) {
			a := settingsOverTabs(t)
			act(a)

			if a.showingSettings() {
				t.Fatal("settings still cover the terminal")
			}

			if a.settingsTab.page == nil {
				t.Fatal("the settings tab should stay open")
			}
		})
	}
}

func TestCloseShortcutClosesSettingsNotTheTerminalBelow(t *testing.T) {
	a := settingsOverTabs(t)
	a.closeCurrent()

	if !a.settingsTab.closing {
		t.Fatal("settings should be closing")
	}

	if a.ws.closingTabs() {
		t.Fatal("the hidden terminal must stay open")
	}
}
