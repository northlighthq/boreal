package desktop

import (
	"image"
	"image/color"
	"sync/atomic"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/termview"
	"github.com/northlighthq/windgate/internal/core/session"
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

func (workspace *workspace) layout(app *App, gtx Context) Dimensions {
	if app.showingSettings() {
		workspace.releaseHidden(nil)
		return app.settingsPage(gtx)
	}

	leaving := app.settingsExit(gtx)

	if leaving <= 0 {
		return workspace.content(app, gtx)
	}

	entering := paint.PushOpacity(gtx.Ops, max(1-2*leaving, 0))
	dims := workspace.content(app, gtx)
	entering.Pop()
	app.paintSettings(gtx.Disabled(), max(2*leaving-1, 0))
	return dims
}

func (workspace *workspace) content(app *App, gtx Context) Dimensions {
	th := app.th()
	tab := workspace.current()
	workspace.releaseHidden(tab)

	if tab == nil {
		kit.Fill(gtx, th.Editor)
		return app.welcome.Layout(gtx)
	}

	if !th.Chrome.Docked {
		kit.Fill(gtx, th.Background)
	}

	app.welcome.Hidden = true

	if tab.rects == nil {
		tab.rects = map[*Pane]image.Rectangle{}
	}

	clear(tab.rects)

	value := tab.appear.Animate(gtx, 1, kit.Slow)

	if value < 1 {
		defer paint.PushOpacity(gtx.Ops, max(value, 0.02)).Pop()
	}

	return workspace.layoutNode(app, gtx, tab, tab.root, image.Point{})
}

func (workspace *workspace) releaseHidden(shown *Tab) {
	if workspace.drawn == shown {
		return
	}

	if workspace.drawn != nil {
		for _, pane := range workspace.drawn.root.panes(nil) {
			pane.view.Release()
		}
	}

	workspace.drawn = shown
}

func (workspace *workspace) update(app *App, gtx Context) {
	workspace.sweep()

	if index, ok := workspace.menu.Chosen(); ok {
		switch {
		case index < len(app.profiles):
			app.NewLocalTab(app.profiles[index])
		case index > len(app.profiles) && index-len(app.profiles)-1 < len(workspace.recent):
			if host, ok := app.vault.Host(workspace.recent[index-len(app.profiles)-1]); ok {
				app.Connect(host)
			}
		}
	}

	for _, tab := range workspace.tabs {
		for _, pane := range tab.root.panes(nil) {
			if pane.connecting.cancelled {
				pane.connecting.cancelled = false
				workspace.closePane(pane)
			}
		}
	}

	for _, tab := range workspace.tabs {
		syncBroadcast(tab)
	}

	for index := 0; index < len(workspace.tabs); index++ {
		if workspace.tabs[index].close.Clicked(gtx) {
			workspace.closeTab(index)
			continue
		}

		for {
			click, ok := workspace.tabs[index].row.Update(gtx)

			if !ok {
				break
			}

			if workspace.tabs[index].closing {
				continue
			}

			workspace.active = index

			if click.NumClicks >= 2 {
				app.chrome.startRename(app, workspace.tabs[index])
				continue
			}

			workspace.focusActive()
		}
	}
}

func (workspace *workspace) layoutNode(app *App, gtx Context, tab *Tab, node *node, origin image.Point) Dimensions {
	if node.leaving != nil {
		return workspace.layoutLeaving(app, gtx, tab, node, origin)
	}

	size := gtx.Constraints.Max

	if node.leaf() {
		gtx.Constraints = layout.Exact(size)
		tab.rects[node.pane] = image.Rectangle{Min: origin, Max: origin.Add(size)}
		dims := node.pane.view.Layout(gtx)
		app.markShown(node.pane)

		app.paneOverlay(gtx, node.pane)
		app.protectedBorder(gtx, node.pane, size)

		dim := app.kit.Animated(gtx, kit.Key(node.pane, 0), kit.B2F(tab.root != node && tab.active != node.pane), kit.Normal)

		if dim > 0 {
			kit.Rect(gtx, image.Rectangle{Max: size}, kit.Fade(app.th().Dim, dim))
		}

		if tab.broadcast {
			app.broadcastMark(gtx, node.pane, size)
		}

		return dims
	}

	total := size.Y

	if node.vertical {
		total = size.X
	}

	node.size = total
	div := gtx.Dp(dividerWidth)

	workspace.dragDivider(gtx, node, total)

	first := int(float32(total-div) * node.ratio)
	second := total - div - first
	opened := node.open.Animate(gtx, 1, kit.Slow)

	if opened < 1 {
		defer clipRect(gtx, size).Pop()
		first = total - int(float32(total-first)*opened)
	}

	var firstSize, secondSize, divOff image.Point

	if node.vertical {
		firstSize = image.Pt(first, size.Y)
		secondSize = image.Pt(second, size.Y)
		divOff = image.Pt(first, 0)
	} else {
		firstSize = image.Pt(size.X, first)
		secondSize = image.Pt(size.X, second)
		divOff = image.Pt(0, first)
	}

	g1 := gtx
	g1.Constraints = layout.Exact(firstSize)
	workspace.layoutNode(app, g1, tab, node.first, origin)

	off := divOff.Add(image.Pt(0, 0))

	if node.vertical {
		off.X += div
	} else {
		off.Y += div
	}

	st := op.Offset(off).Push(gtx.Ops)
	g2 := gtx
	g2.Constraints = layout.Exact(secondSize)
	workspace.layoutNode(app, g2, tab, node.second, origin.Add(off))
	st.Pop()

	dr := image.Rectangle{Min: divOff, Max: divOff.Add(image.Pt(div, size.Y))}
	grab := image.Rect(divOff.X-gtx.Dp(dividerGrab)/2, 0, divOff.X+gtx.Dp(dividerGrab)/2, size.Y)
	cursor := pointer.CursorColResize

	if !node.vertical {
		dr = image.Rectangle{Min: divOff, Max: divOff.Add(image.Pt(size.X, div))}
		grab = image.Rect(0, divOff.Y-gtx.Dp(dividerGrab)/2, size.X, divOff.Y+gtx.Dp(dividerGrab)/2)
		cursor = pointer.CursorRowResize
	}

	kit.Rect(gtx, dr, app.th().Divider)

	area := clip.Rect(grab).Push(gtx.Ops)
	node.drag.Add(gtx.Ops)
	cursor.Add(gtx.Ops)
	area.Pop()

	return Dimensions{Size: size}
}

func (workspace *workspace) dragDivider(gtx Context, node *node, total int) {
	axis := gesture.Vertical

	if node.vertical {
		axis = gesture.Horizontal
	}

	for {
		pointerEvent, ok := node.drag.Update(gtx.Metric, gtx.Source, axis)

		if !ok {
			break
		}

		pos := pointerEvent.Position.Y

		if node.vertical {
			pos = pointerEvent.Position.X
		}

		switch pointerEvent.Kind {
		case pointer.Press:
			node.dragFrom = pos - float32(total)*node.ratio
		case pointer.Drag:
			radius := (pos - node.dragFrom) / float32(total)
			node.ratio = min(max(radius, minRatio), 1-minRatio)
		}
	}
}

func clipRect(gtx Context, size image.Point) clip.Stack {
	return clip.Rect{Max: size}.Push(gtx.Ops)
}
