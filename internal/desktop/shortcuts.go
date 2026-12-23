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

func (a *App) handleShortcuts(gtx C) {
	filters := a.snippetKeys().filters

	for {
		ev, ok := gtx.Event(filters...)

		if !ok {
			return
		}

		e, ok := ev.(key.Event)

		if !ok {
			continue
		}

		if e.State != key.Press || a.modal != nil {
			continue
		}

		if a.runSnippetKey(snippets.Binding{Name: e.Name, Mods: e.Modifiers}.String()) {
			continue
		}

		a.shortcut(e)
	}
}

func (a *App) shortcut(e key.Event) {
	shift := e.Modifiers.Contain(key.ModShift)

	switch e.Name {
	case "P":
		a.palette.Show()
	case "T":
		a.NewLocalTab(a.DefaultProfile())
	case "W":
		a.ws.closeActivePane(a)
	case "D":
		a.ws.split(a, true)
	case "E":
		a.ws.split(a, false)
	case "N":
		a.OpenDocked(base.Right, hosts.NewEditor(a, vault.Host{}))
	case "L":
		a.LockVault()
	case "B":
		a.toggleActiveBroadcast()
	case key.NameTab:
		if shift {
			a.ws.cycle(-1)
		} else {
			a.ws.cycle(1)
		}
	case key.NamePageDown:
		a.ws.cycle(1)
	case key.NamePageUp:
		a.ws.cycle(-1)
	case "1", "2", "3", "4", "5", "6":
		a.tools.toggleIndex(a, int(e.Name[0]-'1'))
	case key.NameLeftArrow:
		a.ws.moveFocus(-1, 0)
	case key.NameRightArrow:
		a.ws.moveFocus(1, 0)
	case key.NameUpArrow:
		a.ws.moveFocus(0, -1)
	case key.NameDownArrow:
		a.ws.moveFocus(0, 1)
	case ",", "S":
		a.OpenSettings()
	}
}
