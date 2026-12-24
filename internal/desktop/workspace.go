package desktop

import (
	"image"
	"image/color"
	"sync/atomic"
	"time"

	"gioui.org/gesture"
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

	vertical bool
	ratio    float32
	a, b     *node
	drag     gesture.Drag
	dragFrom float32
	size     int
	open     kit.Anim
	leaving  *leavingPane
}

func (n *node) leaf() bool {
	return n.pane != nil
}

func (n *node) panes(out []*Pane) []*Pane {
	if n.leaf() {
		return append(out, n.pane)
	}

	out = n.a.panes(out)
	return n.b.panes(out)
}

func (n *node) find(p *Pane, parent *node) (*node, *node) {
	if n.leaf() {
		if n.pane == p {
			return n, parent
		}

		return nil, nil
	}

	if x, par := n.a.find(p, n); x != nil {
		return x, par
	}

	return n.b.find(p, n)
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

func (t *Tab) title() string {
	if t.name != "" {
		return t.name
	}

	if t.active == nil {
		return ""
	}

	return t.active.sess.Title()
}

type workspace struct {
	tabs   []*Tab
	active int
	onShow func()

	menu   kit.Menu
	recent []string
	drawn  *Tab
}

func (w *workspace) current() *Tab {
	if w.active < 0 || w.active >= len(w.tabs) {
		return nil
	}

	return w.tabs[w.active]
}

func (w *workspace) activePane() *Pane {
	if t := w.current(); t != nil {
		return t.active
	}

	return nil
}

func (w *workspace) show(i int) {
	w.active = i
	w.focusActive()

	if w.onShow != nil {
		w.onShow()
	}
}

func (w *workspace) addTab(p *Pane) {
	t := &Tab{root: &node{pane: p}, active: p}
	t.appear.Set(0)
	w.tabs = append(w.tabs, t)
	w.show(len(w.tabs) - 1)
}

func (w *workspace) addGrid(panes []*Pane) {
	w.addTab(panes[0])
	w.tabs[len(w.tabs)-1].root = grid(panes, true)
}

func grid(panes []*Pane, vertical bool) *node {
	if len(panes) == 1 {
		return &node{pane: panes[0]}
	}

	mid := (len(panes) + 1) / 2
	return &node{
		vertical: vertical,
		ratio:    float32(mid) / float32(len(panes)),
		a:        grid(panes[:mid], !vertical),
		b:        grid(panes[mid:], !vertical),
	}
}

func (w *workspace) focusActive() {
	if p := w.activePane(); p != nil {
		p.view.Focus()
	}
}

func (w *workspace) cycle(dir int) {
	n := len(w.tabs)

	for step := 1; step <= n; step++ {
		i := ((w.active+dir*step)%n + n) % n

		if !w.tabs[i].closing {
			w.show(i)
			return
		}
	}
}

func (w *workspace) split(a *App, vertical bool) {
	t := w.current()

	if t == nil {
		a.NewLocalTab(a.DefaultProfile())
		return
	}

	cur := t.active
	var p *Pane

	if cur.sess.Kind == session.SSH {
		p = a.newSSHPane(cur.sess.Target().Host)
	} else {
		p = a.newLocalPane(a.DefaultProfile())
	}

	leaf, _ := t.root.find(cur, nil)
	leaf.split(p, vertical)
	t.active = p
	w.show(w.active)
}

func (w *workspace) closePane(p *Pane) {
	for ti, t := range w.tabs {
		leaf, parent := t.root.find(p, nil)

		if leaf == nil {
			continue
		}

		blank := p.failed() || p.isConnecting()
		p.sess.Close()

		if parent == nil {
			w.closeTab(ti)
			return
		}

		sibling := parent.a

		if sibling == leaf {
			sibling = parent.b
		}

		leaving := parent.leave(leaf, blank)
		*parent = *sibling

		if t == w.current() {
			parent.leaving = leaving
		}

		if t.active == p {
			t.active = parent.panes(nil)[0]
		}

		w.focusActive()
		return
	}
}

func (w *workspace) closeActivePane(a *App) {
	if p := w.activePane(); p != nil {
		w.closePane(p)
	}
}

func (w *workspace) closeTab(i int) {
	t := w.tabs[i]

	if t.closing {
		return
	}

	for _, p := range t.root.panes(nil) {
		p.sess.Close()
	}

	t.closing = true
	t.vanish.Set(1)

	if w.active == i {
		w.active = w.neighbor(i)
	}

	w.focusActive()
}

func (w *workspace) closeTabOf(t *Tab) {
	for i, x := range w.tabs {
		if x == t {
			w.closeTab(i)
			return
		}
	}
}

func (w *workspace) closingTabs() bool {
	for _, t := range w.tabs {
		if t.closing {
			return true
		}
	}

	return false
}

func (w *workspace) neighbor(i int) int {
	for d := 1; d < len(w.tabs); d++ {
		for _, j := range []int{i + d, i - d} {
			if j >= 0 && j < len(w.tabs) && !w.tabs[j].closing {
				return j
			}
		}
	}

	return -1
}

func (w *workspace) sweep() {
	active := w.current()
	kept := w.tabs[:0]

	for _, t := range w.tabs {
		if t.closing && t.vanished {
			continue
		}

		kept = append(kept, t)
	}

	for i := len(kept); i < len(w.tabs); i++ {
		w.tabs[i] = nil
	}

	w.tabs = kept

	w.active = -1

	for i, t := range w.tabs {
		if t == active {
			w.active = i
		}
	}
}

func (w *workspace) closeAll() {
	for _, t := range w.tabs {
		for _, p := range t.root.panes(nil) {
			p.sess.Close()
		}
	}

	w.tabs = nil
}

func (w *workspace) reap(a *App) {
	for _, t := range w.tabs {
		if t.closing {
			continue
		}

		for _, p := range t.root.panes(nil) {
			st, _ := p.sess.State()

			if p.sess.Kind == session.Local && st == session.Closed {
				w.closePane(p)
				a.Invalidate()
				return
			}
		}
	}
}

func (w *workspace) moveFocus(dx, dy int) {
	t := w.current()

	if t == nil || t.active == nil {
		return
	}

	from, ok := t.rects[t.active]

	if !ok {
		return
	}

	c := from.Min.Add(from.Max).Div(2)
	var best *Pane
	bestDist := 1 << 30

	for p, r := range t.rects {
		if p == t.active {
			continue
		}

		pc := r.Min.Add(r.Max).Div(2)
		d := pc.Sub(c)

		if (dx != 0 && d.X*dx <= 0) || (dy != 0 && d.Y*dy <= 0) {
			continue
		}

		dist := d.X*d.X + d.Y*d.Y

		if dist < bestDist {
			best, bestDist = p, dist
		}
	}

	if best != nil {
		t.active = best
		best.view.Focus()
	}
}

func (w *workspace) applyTheme(a *App) {
	for _, t := range w.tabs {
		for _, p := range t.root.panes(nil) {
			p.view.SetTheme(a.th())
		}
	}
}

func (w *workspace) applySettings(a *App) {
	s := a.termSettings()

	for _, t := range w.tabs {
		for _, p := range t.root.panes(nil) {
			p.view.SetSettings(s)
			p.view.SetFonts(a.glyphs)
		}
	}
}
