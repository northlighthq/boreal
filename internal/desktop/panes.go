package desktop

import (
	"image"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"github.com/northlighthq/windgate/internal/common/kit"
)

func (w *workspace) layout(a *App, gtx C) D {
	if a.showingSettings() {
		w.releaseHidden(nil)
		return a.settingsPage(gtx)
	}

	leaving := a.settingsExit(gtx)

	if leaving <= 0 {
		return w.content(a, gtx)
	}

	entering := paint.PushOpacity(gtx.Ops, max(1-2*leaving, 0))
	dims := w.content(a, gtx)
	entering.Pop()
	a.paintSettings(gtx.Disabled(), max(2*leaving-1, 0))
	return dims
}

func (w *workspace) content(a *App, gtx C) D {
	th := a.th()
	t := w.current()
	w.releaseHidden(t)

	if t == nil {
		kit.Fill(gtx, th.Editor)
		return a.welcome.Layout(gtx)
	}

	if !th.Chrome.Docked {
		kit.Fill(gtx, th.Background)
	}

	a.welcome.Hidden = true

	if t.rects == nil {
		t.rects = map[*Pane]image.Rectangle{}
	}

	clear(t.rects)

	v := t.appear.Animate(gtx, 1, kit.Slow)

	if v < 1 {
		defer paint.PushOpacity(gtx.Ops, max(v, 0.02)).Pop()
	}

	return w.layoutNode(a, gtx, t, t.root, image.Point{})
}

func (w *workspace) releaseHidden(shown *Tab) {
	if w.drawn == shown {
		return
	}

	if w.drawn != nil {
		for _, pane := range w.drawn.root.panes(nil) {
			pane.view.Release()
		}
	}

	w.drawn = shown
}

func (w *workspace) update(a *App, gtx C) {
	w.sweep()

	if i, ok := w.menu.Chosen(); ok {
		switch {
		case i < len(a.profiles):
			a.NewLocalTab(a.profiles[i])
		case i > len(a.profiles) && i-len(a.profiles)-1 < len(w.recent):
			if h, ok := a.vault.Host(w.recent[i-len(a.profiles)-1]); ok {
				a.Connect(h)
			}
		}
	}

	for _, t := range w.tabs {
		for _, p := range t.root.panes(nil) {
			if p.connecting.cancelled {
				p.connecting.cancelled = false
				w.closePane(p)
			}
		}
	}

	for _, t := range w.tabs {
		syncBroadcast(t)
	}

	for i := 0; i < len(w.tabs); i++ {
		if w.tabs[i].close.Clicked(gtx) {
			w.closeTab(i)
			continue
		}

		for {
			click, ok := w.tabs[i].row.Update(gtx)

			if !ok {
				break
			}

			if w.tabs[i].closing {
				continue
			}

			w.active = i

			if click.NumClicks >= 2 {
				a.chrome.startRename(a, w.tabs[i])
				continue
			}

			w.focusActive()
		}
	}
}

func (w *workspace) layoutNode(a *App, gtx C, t *Tab, n *node, origin image.Point) D {
	if n.leaving != nil {
		return w.layoutLeaving(a, gtx, t, n, origin)
	}

	size := gtx.Constraints.Max

	if n.leaf() {
		gtx.Constraints = layout.Exact(size)
		t.rects[n.pane] = image.Rectangle{Min: origin, Max: origin.Add(size)}
		dims := n.pane.view.Layout(gtx)
		a.markShown(n.pane)

		a.paneOverlay(gtx, n.pane)
		a.protectedBorder(gtx, n.pane, size)

		dim := a.kit.Animated(gtx, kit.Key(n.pane, 0), kit.B2F(t.root != n && t.active != n.pane), kit.Normal)

		if dim > 0 {
			kit.Rect(gtx, image.Rectangle{Max: size}, kit.Fade(a.th().Dim, dim))
		}

		if t.broadcast {
			a.broadcastMark(gtx, n.pane, size)
		}

		return dims
	}

	total := size.Y

	if n.vertical {
		total = size.X
	}

	n.size = total
	div := gtx.Dp(dividerWidth)

	w.dragDivider(gtx, n, total)

	first := int(float32(total-div) * n.ratio)
	second := total - div - first
	opened := n.open.Animate(gtx, 1, kit.Slow)

	if opened < 1 {
		defer clipRect(gtx, size).Pop()
		first = total - int(float32(total-first)*opened)
	}

	var firstSize, secondSize, divOff image.Point

	if n.vertical {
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
	w.layoutNode(a, g1, t, n.a, origin)

	off := divOff.Add(image.Pt(0, 0))

	if n.vertical {
		off.X += div
	} else {
		off.Y += div
	}

	st := op.Offset(off).Push(gtx.Ops)
	g2 := gtx
	g2.Constraints = layout.Exact(secondSize)
	w.layoutNode(a, g2, t, n.b, origin.Add(off))
	st.Pop()

	dr := image.Rectangle{Min: divOff, Max: divOff.Add(image.Pt(div, size.Y))}
	grab := image.Rect(divOff.X-gtx.Dp(dividerGrab)/2, 0, divOff.X+gtx.Dp(dividerGrab)/2, size.Y)
	cursor := pointer.CursorColResize

	if !n.vertical {
		dr = image.Rectangle{Min: divOff, Max: divOff.Add(image.Pt(size.X, div))}
		grab = image.Rect(0, divOff.Y-gtx.Dp(dividerGrab)/2, size.X, divOff.Y+gtx.Dp(dividerGrab)/2)
		cursor = pointer.CursorRowResize
	}

	kit.Rect(gtx, dr, a.th().Divider)

	area := clip.Rect(grab).Push(gtx.Ops)
	n.drag.Add(gtx.Ops)
	cursor.Add(gtx.Ops)
	area.Pop()

	return D{Size: size}
}

func (w *workspace) dragDivider(gtx C, n *node, total int) {
	axis := gesture.Vertical

	if n.vertical {
		axis = gesture.Horizontal
	}

	for {
		e, ok := n.drag.Update(gtx.Metric, gtx.Source, axis)

		if !ok {
			break
		}

		pos := e.Position.Y

		if n.vertical {
			pos = e.Position.X
		}

		switch e.Kind {
		case pointer.Press:
			n.dragFrom = pos - float32(total)*n.ratio
		case pointer.Drag:
			r := (pos - n.dragFrom) / float32(total)
			n.ratio = min(max(r, minRatio), 1-minRatio)
		}
	}
}

func clipRect(gtx C, size image.Point) clip.Stack {
	return clip.Rect{Max: size}.Push(gtx.Ops)
}
