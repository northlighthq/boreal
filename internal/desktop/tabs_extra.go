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

func (o origin) empty() bool {
	return o.HostID == "" && o.Host == nil && len(o.Command) == 0
}

func (a *App) paneFrom(o origin) (*Pane, bool) {
	switch {
	case o.HostID != "":
		h, ok := a.vault.Host(o.HostID)

		if !ok {
			return nil, false
		}

		return a.newSSHPaneIn(h, o.Dir), true
	case o.Host != nil:
		return a.newSSHPaneIn(*o.Host, o.Dir), true
	case len(o.Command) > 0:
		return a.newLocalPaneIn(shell.Profile{ID: o.Profile, Name: o.Title, Command: o.Command}, o.Dir), true
	}

	return nil, false
}

func (a *App) duplicateTab(t *Tab) {
	if t.active == nil {
		return
	}

	if p, ok := a.paneFrom(t.active.origin); ok {
		a.ws.addTab(p)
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

func (c *chrome) tabX(a *App, gtx C, t *Tab, target, width int) int {
	return c.slideX(a, gtx, &t.track, target, width)
}

func (c *chrome) slideX(a *App, gtx C, tr *tabTrack, target, width int) int {
	if tr.dragging {
		held := min(max(tr.cursor-tr.start.X, 0), float32(max(c.stripSpan-width, 0)))
		a.kit.Animated(gtx, kit.Key(tr, tabSlideKey), held, 0)
		return int(held)
	}

	return int(a.kit.Animated(gtx, kit.Key(tr, tabSlideKey), float32(target), kit.Normal))
}

func (tr *tabTrack) follow(gtx C, e pointer.Event) bool {
	tr.cursor = float32(tr.placedX) + e.Position.X
	dx := tr.cursor - tr.pressAt

	if !tr.dragging && (dx > float32(gtx.Dp(tabDragThreshold)) || -dx > float32(gtx.Dp(tabDragThreshold))) {
		tr.dragging = true
	}

	return tr.dragging
}

func (tr *tabTrack) press(e pointer.Event) {
	tr.start, tr.down, tr.dragging = e.Position, true, false
	tr.pressAt, tr.cursor = float32(tr.placedX)+e.Position.X, float32(tr.placedX)+e.Position.X
}

func (tr *tabTrack) center(width int) float32 {
	return tr.cursor - tr.start.X + float32(width)/2
}

func (c *chrome) trackTab(gtx C, t *Tab, drawnX int, size image.Point) {
	tr := &t.track
	tr.placedX = drawnX
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tr)
}

func (c *chrome) tabEvents(a *App, gtx C, t *Tab, width int) {
	tr := &t.track
	x := tr.placedX

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tr, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})

		if !ok {
			break
		}

		e, ok := ev.(pointer.Event)

		if !ok {
			continue
		}

		switch e.Kind {
		case pointer.Press:
			if e.Buttons.Contain(pointer.ButtonSecondary) {
				c.openTabMenu(a, t, image.Pt(x+int(e.Position.X), int(e.Position.Y)+gtx.Dp(30)))
				continue
			}

			if e.Buttons.Contain(pointer.ButtonTertiary) {
				a.ws.closeTabOf(t)
				continue
			}

			a.settingsTab.shown = false
			tr.press(e)
		case pointer.Drag:
			if !tr.down {
				continue
			}

			if tr.follow(gtx, e) {
				c.reorder(a, t, tr.center(width))
				gtx.Execute(op.InvalidateCmd{})
			}
		case pointer.Release, pointer.Cancel:
			tr.down, tr.dragging = false, false
		}
	}

}

func (c *chrome) reorder(a *App, t *Tab, at float32) {
	from := -1

	for i, x := range a.ws.tabs {
		if x == t {
			from = i
		}
	}

	if from < 0 {
		return
	}

	if c.crossSettings(a, from, at) {
		return
	}

	for i, x := range a.ws.tabs {
		p, ok := c.tabPos[x]

		if !ok || i == from || at < float32(p[0]) || at > float32(p[0]+p[1]) {
			continue
		}

		mid := float32(p[0] + p[1]/2)

		if (i > from && at < mid) || (i < from && at > mid) {
			continue
		}

		active := a.ws.tabs[a.ws.active]
		tabs := append(a.ws.tabs[:from:from], a.ws.tabs[from+1:]...)
		tabs = append(tabs[:i], append([]*Tab{t}, tabs[i:]...)...)
		a.ws.tabs = tabs

		for j, x := range tabs {
			if x == active {
				a.ws.active = j
			}
		}

		return
	}
}

func (c *chrome) openTabMenu(a *App, t *Tab, at image.Point) {
	c.ctxTab = t
	c.tabCtx.Width = 220
	c.tabCtx.Open([]kit.MenuItem{
		tabMenuRename:      {Label: "Rename…", Icon: icons.Edit},
		tabMenuDuplicate:   {Label: "Duplicate", Icon: icons.Copy, Disabled: t.active == nil || t.active.origin.empty()},
		tabMenuSep:         kit.Separator(),
		tabMenuClose:       {Label: "Close", Icon: icons.Close},
		tabMenuCloseOthers: {Label: "Close other tabs", Disabled: len(a.ws.tabs) < 2},
		tabMenuCloseRight:  {Label: "Close tabs to the right", Disabled: a.ws.tabs[len(a.ws.tabs)-1] == t},
	}, at)
}

func (c *chrome) handleTabMenu(a *App) {
	i, ok := c.tabCtx.Chosen()
	t := c.ctxTab

	if !ok || t == nil {
		return
	}

	switch i {
	case tabMenuRename:
		c.startRename(a, t)
	case tabMenuDuplicate:
		a.duplicateTab(t)
	case tabMenuClose:
		a.ws.closeTabOf(t)
	case tabMenuCloseRight:
		for j := len(a.ws.tabs) - 1; j >= 0 && a.ws.tabs[j] != t; j-- {
			a.ws.closeTab(j)
		}
	case tabMenuCloseOthers:
		for j := len(a.ws.tabs) - 1; j >= 0; j-- {
			if a.ws.tabs[j] != t {
				a.ws.closeTab(j)
			}
		}
	}
}

func (c *chrome) startRename(a *App, t *Tab) {
	c.renaming = t
	c.rename.Start(a.kit, t.title())
}

func (c *chrome) renameField(a *App, gtx C, t *Tab) D {
	dims, res := c.rename.Layout(gtx, a.kit, "Tab name")

	switch res {
	case kit.EditCommit:
		text := strings.TrimSpace(c.rename.Text())
		t.name = ""

		if text != t.title() {
			t.name = text
		}

		c.renaming = nil
		a.ws.focusActive()
	case kit.EditCancel:
		c.renaming = nil
		a.ws.focusActive()
	}

	return dims
}

func (c *chrome) handleNewTabMenu(a *App, gtx C) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.newTabTag, Kinds: pointer.Press})

		if !ok {
			break
		}

		press, isPointer := ev.(pointer.Event)

		if !isPointer || !press.Buttons.Contain(pointer.ButtonSecondary) {
			continue
		}

		profiles := a.Profiles()
		items := make([]kit.MenuItem, len(profiles))

		for i, profile := range profiles {
			items[i] = kit.MenuItem{Label: profile.Name, Icon: icons.Terminal}
		}

		c.newTabMenu.Width = newTabMenuWidth
		c.newTabMenu.Open(items, c.newTabAt)
	}

	if i, ok := c.newTabMenu.Chosen(); ok && i < len(a.Profiles()) {
		a.NewLocalTab(a.Profiles()[i])
	}
}
