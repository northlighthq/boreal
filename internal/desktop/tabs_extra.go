package desktop

import (
	"image"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/platform/shell"
)

const (
	tabMenuRename = iota
	tabMenuDuplicate
	tabMenuSep
	tabMenuClose
	tabMenuCloseOthers
	tabMenuCloseRight
)

const tabDragThreshold = 6

type origin struct {
	Profile string      `json:"profile,omitempty"`
	Command []string    `json:"command,omitempty"`
	Title   string      `json:"title,omitempty"`
	HostID  string      `json:"hostId,omitempty"`
	Host    *vault.Host `json:"host,omitempty"`
	Dir     string      `json:"dir,omitempty"`
}

func (origin origin) empty() bool {
	return origin.HostID == "" && origin.Host == nil && len(origin.Command) == 0
}

func (app *App) paneFrom(origin origin) (*Pane, bool) {
	switch {
	case origin.HostID != "":
		host, ok := app.vault.Host(origin.HostID)

		if !ok {
			return nil, false
		}

		return app.newSSHPaneIn(host, origin.Dir), true
	case origin.Host != nil:
		return app.newSSHPaneIn(*origin.Host, origin.Dir), true
	case len(origin.Command) > 0:
		return app.newLocalPaneIn(shell.Profile{ID: origin.Profile, Name: origin.Title, Command: origin.Command}, origin.Dir), true
	}

	return nil, false
}

func (app *App) duplicateTab(tab *Tab) {
	if tab.active == nil {
		return
	}

	if pane, ok := app.paneFrom(tab.active.origin); ok {
		app.ws.addTab(pane)
	}
}

const (
	newTabMenuWidth = 240
	tabSlideKey     = 11
)

type tabTrack struct {
	start    f32.Point
	pressAt  float32
	cursor   float32
	placedX  int
	down     bool
	dragging bool
}

func (chrome *chrome) tabX(app *App, gtx Context, tab *Tab, target, width int) int {
	return chrome.slideX(app, gtx, &tab.track, target, width)
}

func (chrome *chrome) slideX(app *App, gtx Context, tr *tabTrack, target, width int) int {
	if tr.dragging {
		held := min(max(tr.cursor-tr.start.X, 0), float32(max(chrome.stripSpan-width, 0)))
		app.kit.Animated(gtx, kit.Key(tr, tabSlideKey), held, 0)
		return int(held)
	}

	return int(app.kit.Animated(gtx, kit.Key(tr, tabSlideKey), float32(target), kit.Normal))
}

func (tr *tabTrack) follow(gtx Context, pointerEvent pointer.Event) bool {
	tr.cursor = float32(tr.placedX) + pointerEvent.Position.X
	dx := tr.cursor - tr.pressAt

	if !tr.dragging && (dx > float32(gtx.Dp(tabDragThreshold)) || -dx > float32(gtx.Dp(tabDragThreshold))) {
		tr.dragging = true
	}

	return tr.dragging
}

func (tr *tabTrack) press(pointerEvent pointer.Event) {
	tr.start, tr.down, tr.dragging = pointerEvent.Position, true, false
	tr.pressAt, tr.cursor = float32(tr.placedX)+pointerEvent.Position.X, float32(tr.placedX)+pointerEvent.Position.X
}

func (tr *tabTrack) center(width int) float32 {
	return tr.cursor - tr.start.X + float32(width)/2
}

func (chrome *chrome) trackTab(gtx Context, tab *Tab, drawnX int, size image.Point) {
	tr := &tab.track
	tr.placedX = drawnX
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tr)
}

func (chrome *chrome) tabEvents(app *App, gtx Context, tab *Tab, width int) {
	tr := &tab.track
	x := tr.placedX

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tr, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})

		if !ok {
			break
		}

		pointerEvent, ok := ev.(pointer.Event)

		if !ok {
			continue
		}

		switch pointerEvent.Kind {
		case pointer.Press:
			if pointerEvent.Buttons.Contain(pointer.ButtonSecondary) {
				chrome.openTabMenu(app, tab, image.Pt(x+int(pointerEvent.Position.X), int(pointerEvent.Position.Y)+gtx.Dp(30)))
				continue
			}

			if pointerEvent.Buttons.Contain(pointer.ButtonTertiary) {
				app.ws.closeTabOf(tab)
				continue
			}

			app.hideSettings()
			tr.press(pointerEvent)
		case pointer.Drag:
			if !tr.down {
				continue
			}

			if tr.follow(gtx, pointerEvent) {
				chrome.reorder(app, tab, tr.center(width))
				gtx.Execute(op.InvalidateCmd{})
			}
		case pointer.Release, pointer.Cancel:
			tr.down, tr.dragging = false, false
		}
	}

}

func (chrome *chrome) reorder(app *App, tab *Tab, at float32) {
	from := -1

	for index, candidate := range app.ws.tabs {
		if candidate == tab {
			from = index
		}
	}

	if from < 0 {
		return
	}

	if chrome.crossSettings(app, from, at) {
		return
	}

	for index, candidate := range app.ws.tabs {
		place, ok := chrome.tabPos[candidate]

		if !ok || index == from || at < float32(place[0]) || at > float32(place[0]+place[1]) {
			continue
		}

		mid := float32(place[0] + place[1]/2)

		if (index > from && at < mid) || (index < from && at > mid) {
			continue
		}

		active := app.ws.tabs[app.ws.active]
		tabs := append(app.ws.tabs[:from:from], app.ws.tabs[from+1:]...)
		tabs = append(tabs[:index], append([]*Tab{tab}, tabs[index:]...)...)
		app.ws.tabs = tabs

		for next, tab := range tabs {
			if tab == active {
				app.ws.active = next
			}
		}

		return
	}
}

func (chrome *chrome) openTabMenu(app *App, tab *Tab, at image.Point) {
	chrome.ctxTab = tab
	chrome.tabCtx.Width = 220
	chrome.tabCtx.Open([]kit.MenuItem{
		tabMenuRename:      {Label: "Rename…", Icon: icons.Edit},
		tabMenuDuplicate:   {Label: "Duplicate", Icon: icons.Copy, Disabled: tab.active == nil || tab.active.origin.empty()},
		tabMenuSep:         kit.Separator(),
		tabMenuClose:       {Label: "Close", Icon: icons.Close},
		tabMenuCloseOthers: {Label: "Close other tabs", Disabled: len(app.ws.tabs) < 2},
		tabMenuCloseRight:  {Label: "Close tabs to the right", Disabled: app.ws.tabs[len(app.ws.tabs)-1] == tab},
	}, at)
}

func (chrome *chrome) handleTabMenu(app *App) {
	index, ok := chrome.tabCtx.Chosen()
	tab := chrome.ctxTab

	if !ok || tab == nil {
		return
	}

	switch index {
	case tabMenuRename:
		chrome.startRename(app, tab)
	case tabMenuDuplicate:
		app.duplicateTab(tab)
	case tabMenuClose:
		app.ws.closeTabOf(tab)
	case tabMenuCloseRight:
		for next := len(app.ws.tabs) - 1; next >= 0 && app.ws.tabs[next] != tab; next-- {
			app.ws.closeTab(next)
		}
	case tabMenuCloseOthers:
		for next := len(app.ws.tabs) - 1; next >= 0; next-- {
			if app.ws.tabs[next] != tab {
				app.ws.closeTab(next)
			}
		}
	}
}

func (chrome *chrome) startRename(app *App, tab *Tab) {
	chrome.renaming = tab
	chrome.rename.Start(app.kit, tab.title())
}

func (chrome *chrome) renameField(app *App, gtx Context, tab *Tab) Dimensions {
	dims, res := chrome.rename.Layout(gtx, app.kit, "Tab name")

	switch res {
	case kit.EditCommit:
		text := strings.TrimSpace(chrome.rename.Text())
		tab.name = ""

		if text != tab.title() {
			tab.name = text
		}

		chrome.renaming = nil
		app.ws.focusActive()
	case kit.EditCancel:
		chrome.renaming = nil
		app.ws.focusActive()
	}

	return dims
}

func (chrome *chrome) handleNewTabMenu(app *App, gtx Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &chrome.newTabTag, Kinds: pointer.Press})

		if !ok {
			break
		}

		press, isPointer := ev.(pointer.Event)

		if !isPointer || !press.Buttons.Contain(pointer.ButtonSecondary) {
			continue
		}

		profiles := app.Profiles()
		items := make([]kit.MenuItem, len(profiles))

		for index, profile := range profiles {
			items[index] = kit.MenuItem{Label: profile.Name, Icon: icons.Terminal}
		}

		chrome.newTabMenu.Width = newTabMenuWidth
		chrome.newTabMenu.Open(items, chrome.newTabAt)
	}

	if index, ok := chrome.newTabMenu.Chosen(); ok && index < len(app.Profiles()) {
		app.NewLocalTab(app.Profiles()[index])
	}
}
