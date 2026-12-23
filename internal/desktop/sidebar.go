package desktop

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

func (c *chrome) sidebar(a *App, gtx C) D {
	k := a.kit

	a.ws.update(a, gtx)

	if c.sideToggle.Clicked(gtx) {
		a.tools.toggleSide(a, base.Left)
	}

	full := gtx.Dp(a.tools.width[base.Left])

	if a.docked[base.Left] != nil {
		full = gtx.Dp(sidebarFormWidth)
	}

	room := gtx.Constraints.Max.X - gtx.Dp(minMainWidth)
	full = min(full, room)

	if i := a.tools.open[base.Left]; i >= 0 {
		a.tools.shown[base.Left] = i
	}

	target := float32(0)

	if a.tools.open[base.Left] >= 0 && full >= gtx.Dp(minPanelWidth) {
		target = float32(full)
	}

	width := int(k.Animated(gtx, kit.Key(&c.sideToggle, 0), target, kit.Slow))

	if target > 0 && width >= gtx.Dp(minPanelWidth) {
		full = width
	}

	if width <= 0 || a.tools.shown[base.Left] < 0 {
		return D{}
	}

	height := gtx.Constraints.Max.Y
	defer clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(width-full, 0)).Push(gtx.Ops).Pop()

	if p := float32(width) / float32(full); p < 1 {
		defer paint.PushOpacity(gtx.Ops, p*p).Pop()
	}

	gtx.Constraints = layout.Exact(image.Pt(full, height))
	tw := a.tools.list[a.tools.shown[base.Left]]

	if shown := a.tools.shown[base.Left] + 1; shown != c.sideShown {
		if c.sideShown != 0 {
			c.sideSwap.Set(0)
		}

		c.sideShown = shown
	}

	swap := c.sideSwap.Animate(gtx, 1, kit.Slow)

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return c.sidebarTop(a, gtx) }),
		layout.Flexed(1, func(gtx C) D {
			return dockInset(a, layout.Inset{Right: cardMargin, Bottom: cardMargin}).Layout(gtx, func(gtx C) D {
				return c.island(a, gtx, func(gtx C) D {
					if a.docked[base.Left] != nil {
						return layout.Inset{Left: 8, Right: 8, Top: 8}.Layout(gtx, func(gtx C) D {
							a.layoutDocked(gtx, base.Left)
							return D{Size: gtx.Constraints.Max}
						})
					}

					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return layout.Inset{Left: 14, Right: 14, Top: 10}.Layout(gtx, func(gtx C) D { return c.searchBar(a, gtx) })
						}),
						layout.Flexed(1, func(gtx C) D {
							if swap < 1 {
								defer paint.PushOpacity(gtx.Ops, swap).Pop()
							}

							if tw == base.Tool(a.tools.hosts) {
								return a.tools.hosts.Sidebar(gtx)
							}

							return c.toolView(a, gtx, tw)
						}),
					)
				})
			})
		}),
	)

	if a.docked[base.Left] == nil {
		a.tools.resize(a, gtx, base.Left)
		grab := gtx.Dp(resizeGrab)
		edge := full - 1
		area := clip.Rect(image.Rect(edge-grab/2, 0, edge+grab/2, height)).Push(gtx.Ops)
		a.tools.drag[base.Left].Add(gtx.Ops)
		pointer.CursorColResize.Add(gtx.Ops)
		area.Pop()
	}

	return D{Size: image.Pt(width, height)}
}

func (c *chrome) toolView(a *App, gtx C, tw base.Tool) D {
	k := a.kit

	return layout.Inset{Left: 8, Right: 8, Bottom: 8}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 12, Right: 4, Top: 18, Bottom: 4}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.Y = gtx.Dp(26)
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx C) D {
							return k.PanelTitle(gtx, tw.Title())
						}),
						layout.Rigid(func(gtx C) D { return tw.Actions(gtx) }),
					)
				})
			}),
			layout.Flexed(1, func(gtx C) D { return tw.Body(gtx) }),
		)
	})
}

func (c *chrome) sidebarTop(a *App, gtx C) D {
	th := a.th()
	k := a.kit
	height := headerHeight

	if a.trafficLights() {
		height += macLogoHeight
	}

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
	gtx.Constraints = layout.Exact(size)
	moveArea(gtx, size)

	layout.Inset{Left: 6, Right: 16, Top: height - headerHeight + titleTop}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(titleButton)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
			layout.Rigid(func(gtx C) D {
				return k.IconButtonSized(gtx, &c.sideToggle, icons.SidebarLeftClose, false, titleButton, titleIcon, th.TextFaint)
			}),
		)
	})

	return D{Size: size}
}

func (c *chrome) island(a *App, gtx C, w layout.Widget) D {
	th := a.th()
	size := gtx.Constraints.Max
	r := image.Rectangle{Max: size}
	radius := gtx.Dp(th.RadiusLarge)

	if th.Chrome.Docked {
		kit.Rect(gtx, r, th.Panel)
		gtx.Constraints = layout.Exact(size)
		w(gtx)
		return D{Size: size}
	}

	kit.RRect(gtx, r, radius, th.Editor)
	content := clip.UniformRRect(r, radius).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(size)
	w(gtx)
	content.Pop()
	kit.Border(gtx, r, radius, 1, th.Border)
	return D{Size: size}
}

const formSheetGap = unit.Dp(8)

func (c *chrome) formIsland(a *App, gtx C, w layout.Widget) D {
	if !a.th().Chrome.Docked {
		return c.island(a, gtx, w)
	}

	th := a.th()
	full := gtx.Constraints.Max
	gap := gtx.Dp(formSheetGap)
	radius := gtx.Dp(th.RadiusLarge)
	sheet := clip.RRect{Rect: image.Rect(gap, 0, full.X+radius, full.Y+radius), NW: radius}
	paint.FillShape(gtx.Ops, th.Editor, sheet.Op(gtx.Ops))
	content := sheet.Push(gtx.Ops)
	offset := op.Offset(image.Pt(gap, 0)).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(image.Pt(full.X-gap, full.Y))
	w(gtx)
	offset.Pop()
	content.Pop()
	paint.FillShape(gtx.Ops, th.Divider, clip.Stroke{Path: sheet.Path(gtx.Ops), Width: float32(gtx.Dp(dockLine))}.Op())
	return D{Size: full}
}
