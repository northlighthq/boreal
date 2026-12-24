package desktop

import (
	"image"
	"image/color"
	"sync/atomic"
	"time"

	"gioui.org/gesture"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/termview"
	"github.com/windgatesh/windgate/internal/core/session"
)

const (
	tabMaxWidth  = unit.Dp(200)
	tabMinWidth  = unit.Dp(96)
	dividerWidth = unit.Dp(1)
	dividerGrab  = unit.Dp(6)
	minRatio     = 0.15
)

type Pane struct {
	mirrored   bool
	cast       bool
	castLabel  widget.Clickable
	origin     origin
	stats      paneStats
	connecting connecting
	failure    failure
	sess       *session.Session
	view       *termview.View
	color      color.NRGBA
	icon       *icons.Icon
	asker      *int
	shownAt    *atomic.Uint64
}

type node struct {
	pane *Pane

	vertical      bool
	ratio         float32
	first, second *node
	drag          gesture.Drag
	dragFrom      float32
	size          int
	open          kit.Anim
	leaving       *leavingPane
}

func (node *node) leaf() bool {
	return node.pane != nil
}

func (node *node) panes(out []*Pane) []*Pane {
	if node.leaf() {
		return append(out, node.pane)
	}

	out = node.first.panes(out)
	return node.second.panes(out)
}

func (node *node) find(pane *Pane, parent *node) (*node, *node) {
	if node.leaf() {
		if node.pane == pane {
			return node, parent
		}

		return nil, nil
	}

	if found, par := node.first.find(pane, node); found != nil {
		return found, par
	}

	return node.second.find(pane, node)
}

type Tab struct {
	broadcast bool
	name      string
	track     tabTrack
	root      *node
	active    *Pane
	row       widget.Clickable
	seen      time.Time

	appear   kit.Anim
	vanish   kit.Anim
	closing  bool
	vanished bool
	close    widget.Clickable
	rects    map[*Pane]image.Rectangle
}

func (tab *Tab) title() string {
	if tab.name != "" {
		return tab.name
	}

	if tab.active == nil {
		return ""
	}

	return tab.active.sess.Title()
}

type workspace struct {
	tabs   []*Tab
	active int
	onShow func()

	menu   kit.Menu
	recent []string
	drawn  *Tab
}

func (workspace *workspace) current() *Tab {
	if workspace.active < 0 || workspace.active >= len(workspace.tabs) {
		return nil
	}

	return workspace.tabs[workspace.active]
}

func (workspace *workspace) activePane() *Pane {
	if tab := workspace.current(); tab != nil {
		return tab.active
	}

	return nil
}

func (workspace *workspace) show(index int) {
	workspace.active = index
	workspace.focusActive()

	if workspace.onShow != nil {
		workspace.onShow()
	}
}

func (workspace *workspace) addTab(pane *Pane) {
	tab := &Tab{root: &node{pane: pane}, active: pane}
	tab.appear.Set(0)
	workspace.tabs = append(workspace.tabs, tab)
	workspace.show(len(workspace.tabs) - 1)
}

func (workspace *workspace) addGrid(panes []*Pane) {
	workspace.addTab(panes[0])
	workspace.tabs[len(workspace.tabs)-1].root = grid(panes, true)
}

func grid(panes []*Pane, vertical bool) *node {
	if len(panes) == 1 {
		return &node{pane: panes[0]}
	}

	mid := (len(panes) + 1) / 2
	return &node{
		vertical: vertical,
		ratio:    float32(mid) / float32(len(panes)),
		first:    grid(panes[:mid], !vertical),
		second:   grid(panes[mid:], !vertical),
	}
}

func (workspace *workspace) focusActive() {
	if pane := workspace.activePane(); pane != nil {
		pane.view.Focus()
	}
}

func (workspace *workspace) cycle(dir int) {
	count := len(workspace.tabs)

	for step := 1; step <= count; step++ {
		index := ((workspace.active+dir*step)%count + count) % count

		if !workspace.tabs[index].closing {
			workspace.show(index)
			return
		}
	}
}

func (workspace *workspace) split(app *App, vertical bool) {
	tab := workspace.current()

	if tab == nil {
		app.NewLocalTab(app.DefaultProfile())
		return
	}

	cur := tab.active
	var pane *Pane

	if cur.sess.Kind == session.SSH {
		pane = app.newSSHPane(cur.sess.Target().Host)
	} else {
		pane = app.newLocalPane(app.DefaultProfile())
	}

	leaf, _ := tab.root.find(cur, nil)
	leaf.split(pane, vertical)
	tab.active = pane
	workspace.show(workspace.active)
}

func (workspace *workspace) closePane(pane *Pane) {
	for ti, tab := range workspace.tabs {
		leaf, parent := tab.root.find(pane, nil)

		if leaf == nil {
			continue
		}

		blank := pane.failed() || pane.isConnecting()
		pane.sess.Close()

		if parent == nil {
			workspace.closeTab(ti)
			return
		}

		sibling := parent.first

		if sibling == leaf {
			sibling = parent.second
		}

		leaving := parent.leave(leaf, blank)
		*parent = *sibling

		if tab == workspace.current() {
			parent.leaving = leaving
		}

		if tab.active == pane {
			tab.active = parent.panes(nil)[0]
		}

		workspace.focusActive()
		return
	}
}

func (workspace *workspace) closeActivePane(app *App) {
	if pane := workspace.activePane(); pane != nil {
		workspace.closePane(pane)
	}
}

func (workspace *workspace) closeTab(index int) {
	tab := workspace.tabs[index]

	if tab.closing {
		return
	}

	for _, pane := range tab.root.panes(nil) {
		pane.sess.Close()
	}

	tab.closing = true
	tab.vanish.Set(1)

	if workspace.active == index {
		workspace.active = workspace.neighbor(index)
	}

	workspace.focusActive()
}

func (workspace *workspace) closeTabOf(tab *Tab) {
	for index, candidate := range workspace.tabs {
		if candidate == tab {
			workspace.closeTab(index)
			return
		}
	}
}

func (workspace *workspace) closingTabs() bool {
	for _, tab := range workspace.tabs {
		if tab.closing {
			return true
		}
	}

	return false
}

func (workspace *workspace) neighbor(index int) int {
	for distance := 1; distance < len(workspace.tabs); distance++ {
		for _, next := range []int{index + distance, index - distance} {
			if next >= 0 && next < len(workspace.tabs) && !workspace.tabs[next].closing {
				return next
			}
		}
	}

	return -1
}

func (workspace *workspace) sweep() {
	active := workspace.current()
	kept := workspace.tabs[:0]

	for _, tab := range workspace.tabs {
		if tab.closing && tab.vanished {
			continue
		}

		kept = append(kept, tab)
	}

	for count := len(kept); count < len(workspace.tabs); count++ {
		workspace.tabs[count] = nil
	}

	workspace.tabs = kept

	workspace.active = -1

	for index, tab := range workspace.tabs {
		if tab == active {
			workspace.active = index
		}
	}
}

func (workspace *workspace) closeAll() {
	for _, tab := range workspace.tabs {
		for _, pane := range tab.root.panes(nil) {
			pane.sess.Close()
		}
	}

	workspace.tabs = nil
}

func (workspace *workspace) reap(app *App) {
	for _, tab := range workspace.tabs {
		if tab.closing {
			continue
		}

		for _, pane := range tab.root.panes(nil) {
			st, _ := pane.sess.State()

			if pane.sess.Kind == session.Local && st == session.Closed {
				workspace.closePane(pane)
				app.Invalidate()
				return
			}
		}
	}
}

func (workspace *workspace) moveFocus(dx, dy int) {
	tab := workspace.current()

	if tab == nil || tab.active == nil {
		return
	}

	from, ok := tab.rects[tab.active]

	if !ok {
		return
	}

	point := from.Min.Add(from.Max).Div(2)
	var best *Pane
	bestDist := 1 << 30

	for pane, area := range tab.rects {
		if pane == tab.active {
			continue
		}

		pc := area.Min.Add(area.Max).Div(2)
		distance := pc.Sub(point)

		if (dx != 0 && distance.X*dx <= 0) || (dy != 0 && distance.Y*dy <= 0) {
			continue
		}

		dist := distance.X*distance.X + distance.Y*distance.Y

		if dist < bestDist {
			best, bestDist = pane, dist
		}
	}

	if best != nil {
		tab.active = best
		best.view.Focus()
	}
}

func (workspace *workspace) applyTheme(app *App) {
	for _, tab := range workspace.tabs {
		for _, pane := range tab.root.panes(nil) {
			pane.view.SetTheme(app.th())
		}
	}
}

func (workspace *workspace) applySettings(app *App) {
	settings := app.termSettings()

	for _, tab := range workspace.tabs {
		for _, pane := range tab.root.panes(nil) {
			pane.view.SetSettings(settings)
			pane.view.SetFonts(app.glyphs)
		}
	}
}
