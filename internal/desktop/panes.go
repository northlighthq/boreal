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
