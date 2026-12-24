package desktop

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/hosts"
	"github.com/northlighthq/windgate/internal/desktop/snippets"
)

func shortcutFilters() []event.Filter {
	var filters []event.Filter

	for _, mods := range keys.App {
		for _, name := range appShortcutKeys {
			filters = append(filters, key.Filter{Name: name, Required: mods})
		}
	}

	filters = append(filters,
		key.Filter{Name: key.NameTab, Required: key.ModCtrl, Optional: key.ModShift},
		key.Filter{Name: key.NamePageDown, Required: key.ModCtrl},
		key.Filter{Name: key.NamePageUp, Required: key.ModCtrl},
		key.Filter{Name: "1", Required: key.ModAlt},
		key.Filter{Name: "2", Required: key.ModAlt},
		key.Filter{Name: "3", Required: key.ModAlt},
		key.Filter{Name: "4", Required: key.ModAlt},
		key.Filter{Name: "5", Required: key.ModAlt},
		key.Filter{Name: "6", Required: key.ModAlt},
		key.Filter{Name: key.NameLeftArrow, Required: key.ModAlt},
		key.Filter{Name: key.NameRightArrow, Required: key.ModAlt},
		key.Filter{Name: key.NameUpArrow, Required: key.ModAlt},
		key.Filter{Name: key.NameDownArrow, Required: key.ModAlt},
		key.Filter{Name: ",", Required: key.ModCtrl},
		key.Filter{Name: "S", Required: key.ModCtrl | key.ModAlt},
	)

	if keys.Command != 0 {
		filters = append(filters, key.Filter{Name: ",", Required: keys.Command})
	}

	return filters
}

func (app *App) handleShortcuts(gtx Context) {
	filters := app.snippetKeys().filters

	for {
		ev, ok := gtx.Event(filters...)

		if !ok {
			return
		}

		keyEvent, ok := ev.(key.Event)

		if !ok {
			continue
		}

		if keyEvent.State != key.Press || app.modal != nil {
			continue
		}

		if app.runSnippetKey(snippets.Binding{Name: keyEvent.Name, Mods: keyEvent.Modifiers}.String()) {
			continue
		}

		app.shortcut(keyEvent)
	}
}

func (app *App) shortcut(keyEvent key.Event) {
	shift := keyEvent.Modifiers.Contain(key.ModShift)

	switch keyEvent.Name {
	case "P":
		app.palette.Show()
	case "T":
		app.NewLocalTab(app.DefaultProfile())
	case "W":
		app.closeCurrent()
	case "D":
		app.ws.split(app, true)
	case "E":
		app.ws.split(app, false)
	case "N":
		app.OpenDocked(base.Right, hosts.NewEditor(app, vault.Host{}))
	case "L":
		app.LockVault()
	case "B":
		app.toggleActiveBroadcast()
	case key.NameTab:
		if shift {
			app.ws.cycle(-1)
		} else {
			app.ws.cycle(1)
		}
	case key.NamePageDown:
		app.ws.cycle(1)
	case key.NamePageUp:
		app.ws.cycle(-1)
	case "1", "2", "3", "4", "5", "6":
		app.tools.toggleIndex(app, int(keyEvent.Name[0]-'1'))
	case key.NameLeftArrow:
		app.ws.moveFocus(-1, 0)
	case key.NameRightArrow:
		app.ws.moveFocus(1, 0)
	case key.NameUpArrow:
		app.ws.moveFocus(0, -1)
	case key.NameDownArrow:
		app.ws.moveFocus(0, 1)
	case ",", "S":
		app.OpenSettings()
	}
}
