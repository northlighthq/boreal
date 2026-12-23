package desktop

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/session"
)

const (
	tabHeight       = unit.Dp(36)
	tabInfoW        = unit.Dp(320)
	stripScrollStep = unit.Dp(48)
	stripScrollMax  = 1 << 20
)

type tabStrip struct {
	over     bool
	scrolled bool
	wheel    float32
	first    int
	held     int
	width    int
	seen     *Tab
}

func (c *chrome) tabStrip(a *App, gtx C) D {
	k := a.kit
	th := a.th()
	c.handleTabMenu(a)
	a.markSeenTabs(gtx.Now)

	if c.newTab.Clicked(gtx) {
		a.NewLocalTab(a.DefaultProfile())
	}

	c.handleNewTabMenu(a, gtx)

	if i, ok := c.tabMenu.Chosen(); ok && i < len(c.hiddenTabs) {
		a.ws.active = c.hiddenTabs[i]
		a.ws.focusActive()
	}

	tabs := a.ws.tabs
	h := gtx.Constraints.Max.Y
	plus := gtx.Dp(28) + gtx.Dp(6)
	more := gtx.Dp(48)
	avail := gtx.Constraints.Max.X - plus
	minW, maxW := gtx.Dp(tabMinWidth), gtx.Dp(tabMaxWidth)

	chipW := a.settingsChipWidth(gtx, maxW)
	avail -= chipW

	n := len(tabs)
	fit := n

	if n*minW > avail {
		fit = max(1, (avail-more)/minW)
	}

	w := maxW

	if fit > 0 {
		w = min(maxW, (avail-b2i(fit < n)*more)/fit)
	}

	c.stripEvents(gtx, w, n-fit)
	w = c.holdWidth(a, w)
	first := c.tabWindow(a, n, fit)
	visible := make([]int, 0, fit)

	for i := first; i < n && len(visible) < fit; i++ {
		visible = append(visible, i)
	}

	shown := map[int]bool{}

	for _, i := range visible {
		shown[i] = true
	}

	c.hiddenTabs = c.hiddenTabs[:0]

	for i, t := range tabs {
		if !shown[i] && !t.closing {
			c.hiddenTabs = append(c.hiddenTabs, i)
		}

		if !shown[i] && t.closing {
			t.vanished = true
		}
	}

	if current := a.ws.current(); current != nil {
		c.tabEvents(a, gtx, current, w)
	}

	c.settingsEvents(a, gtx, chipW)
	slot := a.settingsSlot()
	chipX := -1
	x := 0
	pos := map[int][2]int{}

	for _, i := range visible {
		if chipW > 0 && chipX < 0 && i >= slot {
			chipX, x = x, x+chipW
		}

		t := tabs[i]
		v := t.appear.Animate(gtx, 1, kit.Slow)

		if t.closing {
			if v = t.vanish.Leave(gtx, 0, kit.Slow); v <= 0.001 {
				t.vanished = true
				continue
			}
		}

		pos[i] = [2]int{x, int(float32(w) * v)}
		x += pos[i][1]
	}

	if chipW > 0 && chipX < 0 {
		chipX, x = x, x+chipW
	}

	c.stripSpan = x
	c.settingsX, c.settingsW = chipX, chipW
	c.tabPos = map[*Tab][2]int{}

	for i, p := range pos {
		c.tabPos[tabs[i]] = p
	}

	p, ok := pos[a.activeTerminalTab()]

	if a.showingSettings() {
		p, ok = [2]int{c.slideX(a, gtx, &a.settingsTab.track, chipX, chipW), chipW}, true
	}

	follow := kit.Normal

	if !ok && chipW > 0 && a.settingsTab.closing && a.settingsTab.lit {
		p, ok = [2]int{chipX, chipW}, true
		follow = 0
	}

	if ok {
		ax := int(k.Animated(gtx, kit.Key(&c.tabPos, 0), float32(p[0]), follow))

		if current := a.ws.current(); !a.showingSettings() && current != nil && current.track.dragging {
			ax = c.tabX(a, gtx, current, p[0], p[1])
			k.Animated(gtx, kit.Key(&c.tabPos, 0), float32(ax), 0)
		}

		if a.showingSettings() && a.settingsTab.track.dragging {
			ax = p[0]
			k.Animated(gtx, kit.Key(&c.tabPos, 0), float32(ax), 0)
		}

		aw := int(k.Animated(gtx, kit.Key(&c.tabPos, 1), float32(p[1]), follow))
		th0 := gtx.Dp(tabHeight)
		st := op.Offset(image.Pt(ax, h-th0)).Push(gtx.Ops)
		c.activeTab(a, gtx, ax, aw, th0)
		st.Pop()
	}

	for j, i := range visible {
		p, ok := pos[i]

		if !ok || i == a.activeTerminalTab() {
			continue
		}

		c.tab(a, gtx, i, p[0], p[1], false)
		next := -1

		if j+1 < len(visible) {
			next = visible[j+1]
		}

		if next != a.activeTerminalTab() && !tabs[i].row.Hovered() && (next < 0 || !tabs[next].row.Hovered()) {
			lh := gtx.Dp(16)
			top := h - gtx.Dp(tabHeight) + (gtx.Dp(tabHeight)-lh)/2
			kit.Rect(gtx, image.Rect(p[0]+p[1]-1, top, p[0]+p[1], top+lh), th.Divider)
		}
	}

	if p, ok := pos[a.activeTerminalTab()]; ok {
		c.tab(a, gtx, a.ws.active, p[0], p[1], true)
	}

	c.settingsTabChip(a, gtx, c.slideX(a, gtx, &a.settingsTab.track, chipX, chipW), chipW)

	top := h - gtx.Dp(tabHeight) + (gtx.Dp(tabHeight)-gtx.Dp(28))/2

	if len(c.hiddenTabs) > 0 {
		if c.moreTabs.Clicked(gtx) {
			items := make([]kit.MenuItem, len(c.hiddenTabs))

			for j, i := range c.hiddenTabs {
				ic := icons.Terminal

				if tabs[i].active.sess.Kind == session.SSH {
					ic = icons.Server
				}

				items[j] = kit.MenuItem{Label: tabs[i].title(), Icon: ic}
			}

			c.tabMenu.Width = 240
			c.tabMenu.Open(items, image.Pt(x, top+gtx.Dp(32)))
		}

		st := op.Offset(image.Pt(x+gtx.Dp(2), top)).Push(gtx.Ops)
		dims := c.moreTabsButton(a, gtx, len(c.hiddenTabs))
		st.Pop()
		x += dims.Size.X + gtx.Dp(2)
	}

	k.Menu(gtx, &c.tabMenu)
	k.Menu(gtx, &c.tabCtx)

	st := op.Offset(image.Pt(x+gtx.Dp(4), top)).Push(gtx.Ops)
	plusDims := k.IconButtonSized(gtx, &c.newTab, icons.PlusOutline, false, 28, 16, th.TextMuted)
	c.buttonTip(a, gtx, &c.newTab, plusDims.Size, "New terminal · right click for more", "Ctrl+Shift+T", tipBelowStart)
	plusArea := clip.Rect{Max: plusDims.Size}.Push(gtx.Ops)
	plusPass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &c.newTabTag)
	plusPass.Pop()
	plusArea.Pop()
	st.Pop()
	c.newTabAt = image.Pt(x+gtx.Dp(4), top+gtx.Dp(32))
	k.Menu(gtx, &c.newTabMenu)

	size := image.Pt(max(x+plus, gtx.Constraints.Max.X), h)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &c.strip)
	pass.Pop()
	area.Pop()

	return D{Size: size}
}

func (c *chrome) stripEvents(gtx C, w, overflow int) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &c.strip,
			Kinds:   pointer.Enter | pointer.Leave | pointer.Move | pointer.Cancel | pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -stripScrollMax, Max: stripScrollMax},
			ScrollY: pointer.ScrollRange{Min: -stripScrollMax, Max: stripScrollMax},
		})

		if !ok {
			return
		}

		e, ok := ev.(pointer.Event)

		if !ok {
			continue
		}

		switch e.Kind {
		case pointer.Enter, pointer.Move:
			c.strip.over = true
		case pointer.Leave, pointer.Cancel:
			c.strip.over = false
		case pointer.Scroll:
			c.scrollTabs(e.Scroll.X+e.Scroll.Y, float32(gtx.Dp(stripScrollStep)), overflow)
		}
	}
}

func (c *chrome) scrollTabs(delta, step float32, overflow int) {
	if overflow <= 0 {
		c.strip.wheel = 0
		return
	}

	c.strip.wheel += delta
	steps := int(c.strip.wheel / step)

	if steps == 0 {
		return
	}

	c.strip.wheel -= float32(steps) * step
	c.strip.first = min(max(c.strip.first+steps, 0), overflow)
	c.strip.scrolled = true
}

func (c *chrome) tabWindow(a *App, n, fit int) int {
	if t := a.ws.current(); t != c.strip.seen {
		c.strip.seen = t
		c.strip.scrolled = false
	}

	if act := a.ws.active; !c.strip.scrolled && act >= 0 {
		c.strip.first = min(c.strip.first, act)
		c.strip.first = max(c.strip.first, act-fit+1)
	}

	c.strip.first = min(max(c.strip.first, 0), max(n-fit, 0))
	return c.strip.first
}

func (c *chrome) holdWidth(a *App, w int) int {
	switch {
	case !c.strip.over:
		c.strip.held = 0
	case c.strip.held == 0 && a.ws.closingTabs():
		c.strip.held = c.strip.width
	}

	if c.strip.held > 0 {
		return min(w, c.strip.held)
	}

	c.strip.width = w
	return w
}

func (c *chrome) moreTabsButton(a *App, gtx C, hidden int) D {
	k := a.kit
	th := a.th()
	return c.moreTabs.Layout(gtx, func(gtx C) D {
		hv := k.Hover(gtx, kit.Key(&c.moreTabs, 0), c.moreTabs.Hovered())
		size := image.Pt(gtx.Dp(44), gtx.Dp(28))
		bg := kit.Lerp(kit.Fade(th.Hover, hv*2), th.Selection, kit.B2F(c.tabMenu.IsOpen()))

		if bg.A > 0 {
			kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.RadiusSmall), bg)
		}

		gtx.Constraints = layout.Exact(size)
		layout.Center.Layout(gtx, func(gtx C) D {
			fg := kit.Lerp(th.TextMuted, th.Text, hv)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: fg}, strconv.Itoa(hidden))
				}),
				layout.Rigid(kit.Gap(2)),
				layout.Rigid(func(gtx C) D { return icons.ExpandMore.Layout(gtx, 14, fg) }),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return D{Size: size}
	})
}

func b2i(b bool) int {
	if b {
		return 1
	}

	return 0
}

func (c *chrome) tab(a *App, gtx C, i, x, w int, active bool) {
	k := a.kit
	th := a.th()
	t := a.ws.tabs[i]
	c.tabEvents(a, gtx, t, w)
	x = c.tabX(a, gtx, t, x, w)

	th0 := gtx.Dp(tabHeight)
	y := gtx.Constraints.Max.Y - th0
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	size := image.Pt(w, th0)

	hv := k.Hover(gtx, kit.Key(&t.row, 9), t.row.Hovered())

	v := t.appear.Animate(gtx, 1, kit.Slow)

	if t.closing {
		v = min(v, t.vanish.Leave(gtx, 0, kit.Slow))
	}

	if v <= 0.01 {
		return
	}

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	switch {
	case !active && hv > 0:
		r := image.Rect(gtx.Dp(3), gtx.Dp(4), w-gtx.Dp(3), th0-gtx.Dp(4))
		kit.RRect(gtx, r, gtx.Dp(th.RadiusSmall), kit.Fade(th.Hover, hv*2))
	}

	if a.tabProtected(t) {
		bar := gtx.Dp(2)
		pad := gtx.Dp(8)
		kit.RRect(gtx, image.Rect(pad, 0, w-pad, bar), bar/2, th.Danger)
	}

	title := t.title()

	if n := len(t.root.panes(nil)); n > 1 {
		title += " (" + strconv.Itoa(n) + ")"
	}

	unread := c.tabUnread(a, gtx, t)
	fg := kit.Lerp(kit.Lerp(th.TextMuted, th.Text, max(hv, unread)), th.Text, kit.B2F(active))
	fg = kit.Fade(fg, v*v)

	t.row.Layout(gtx, func(gtx C) D {
		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 12, Right: 6}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return c.tabIcon(a, gtx, t, fg) }),
				layout.Rigid(func(gtx C) D {
					if !a.settings.TabIcons && !c.tabBusy(t) && !a.waiting(t) {
						return D{}
					}

					return kit.Gap(8)(gtx)
				}),
				layout.Flexed(1, func(gtx C) D {
					gtx.Constraints.Min.Y = th0
					return layout.W.Layout(gtx, func(gtx C) D {
						if c.renaming == t {
							return c.renameField(a, gtx, t)
						}

						return k.Label(gtx, kit.TextStyle{Color: fg, MaxLines: 1}, title)
					})
				}),
				layout.Rigid(func(gtx C) D {
					sz := image.Pt(gtx.Dp(22), gtx.Dp(22))

					if t.closing || !(active || t.row.Hovered() || t.close.Hovered()) {
						return D{Size: sz}
					}

					return k.IconButtonSized(gtx, &t.close, icons.Close, false, 22, 13, th.TextMuted)
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return D{Size: size}
	})

	c.trackTab(gtx, t, x, size)
}

func (c *chrome) tabIcon(a *App, gtx C, t *Tab, fg color.NRGBA) D {
	th := a.th()
	px := gtx.Dp(16)
	sz := image.Pt(px, px)
	st, _ := t.active.sess.State()
	ssh := t.active.sess.Kind == session.SSH

	if a.waiting(t) {
		pulse := 0.55 + 0.45*float32(math.Cos(float64(gtx.Now.UnixMilli()%1400)/1400*2*math.Pi))
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(50 * time.Millisecond)})
		return icons.Lock.Layout(gtx, 16, kit.Fade(th.Accent, pulse))
	}

	switch {
	case ssh && st == session.Connecting:
		spinner(gtx, px, fg, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
		return D{Size: sz}
	case ssh && st == session.Failed:
		gtx.Constraints = layout.Exact(sz)
		layout.Center.Layout(gtx, func(gtx C) D { return kit.Dot(gtx, th.Danger, 8) })
		return D{Size: sz}
	}

	if !a.settings.TabIcons {
		return D{}
	}

	if t.active.sess.Kind == session.SSH {
		return icons.Server.Layout(gtx, 16, fg)
	}

	return icons.Terminal.Layout(gtx, 16, fg)
}

func (a *App) waiting(t *Tab) bool {
	for _, p := range t.root.panes(nil) {
		if p.asker != nil && a.prompts.find(p.asker) != nil {
			return true
		}
	}

	return false
}

func (c *chrome) tabBusy(t *Tab) bool {
	st, _ := t.active.sess.State()
	return t.active.sess.Kind == session.SSH && (st == session.Connecting || st == session.Failed)
}

func (c *chrome) activeTab(a *App, gtx C, x, w, h int) {
	if w < gtx.Dp(24) {
		return
	}

	th := a.th()

	switch a.settings.TabStyle {
	case "pill":
		in := gtx.Dp(4)
		kit.RRect(gtx, image.Rect(gtx.Dp(2), in, w-gtx.Dp(2), h-in), (h-2*in)/2, th.Selection)
	case "underline":
		bar := gtx.Dp(2)
		pad := gtx.Dp(10)
		kit.RRect(gtx, image.Rect(pad, h-bar-gtx.Dp(2), w-pad, h-gtx.Dp(2)), bar/2, th.Accent)
	default:
		if th.Chrome.Docked {
			radius := gtx.Dp(th.Radius)
			tab := clip.RRect{Rect: image.Rect(0, 0, w, h+gtx.Dp(dockLine)), NW: radius, NE: radius}
			fill := th.Editor

			if a.showingTerminal() {
				fill = th.Background
				c.paintTabImage(a, gtx, tab, x, h)
			}

			paint.FillShape(gtx.Ops, fill, tab.Op(gtx.Ops))
			outline := clip.Rect(image.Rect(-radius, -radius, w+radius, h)).Push(gtx.Ops)
			paint.FillShape(gtx.Ops, th.Divider, clip.Stroke{Path: tab.Path(gtx.Ops), Width: float32(gtx.Dp(dockLine))}.Op())
			outline.Pop()
			return
		}

		paint.FillShape(gtx.Ops, th.Editor, clip.Outline{Path: tabShape(gtx, image.Pt(w, h+1))}.Op())
	}
}

func (c *chrome) paintTabImage(a *App, gtx C, tab clip.RRect, x, h int) {
	if !a.termImage.loaded || c.sheetSize == (image.Point{}) {
		return
	}

	defer tab.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(-(c.stripX + x), h)).Push(gtx.Ops).Pop()
	a.paintTermImage(gtx, c.sheetSize, gtx.Dp(headerHeight))
}

func spinner(gtx C, px int, c color.NRGBA, now time.Time) {
	s := float32(px)
	center := f32.Pt(s/2, s/2)
	r := s * 0.38
	turn := float64(now.UnixMilli()%900) / 900 * 2 * math.Pi
	start := f32.Pt(center.X+r*float32(math.Cos(turn)), center.Y+r*float32(math.Sin(turn)))

	track := clip.Ellipse{Min: image.Pt(int(center.X-r), int(center.Y-r)), Max: image.Pt(int(center.X+r), int(center.Y+r))}
	paint.FillShape(gtx.Ops, kit.Fade(c, 0.2), clip.Stroke{Path: track.Path(gtx.Ops), Width: max(s/9, 1.5)}.Op())

	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(start)
	p.Arc(center.Sub(start), center.Sub(start), 1.5*math.Pi)
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: max(s/9, 1.5)}.Op())
}

func tabShape(gtx C, size image.Point) clip.PathSpec {
	w, h := float32(size.X), float32(size.Y)
	r := float32(gtx.Dp(9))
	f := float32(gtx.Dp(7))
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(-f, h))
	p.QuadTo(f32.Pt(0, h), f32.Pt(0, h-f))
	p.LineTo(f32.Pt(0, r))
	p.QuadTo(f32.Pt(0, 0), f32.Pt(r, 0))
	p.LineTo(f32.Pt(w-r, 0))
	p.QuadTo(f32.Pt(w, 0), f32.Pt(w, r))
	p.LineTo(f32.Pt(w, h-f))
	p.QuadTo(f32.Pt(w, h), f32.Pt(w+f, h))
	p.Close()
	return p.End()
}
