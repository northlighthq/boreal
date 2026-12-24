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

func (chrome *chrome) sidebar(app *App, gtx Context) Dimensions {
	ui := app.kit

	app.ws.update(app, gtx)

	if chrome.sideToggle.Clicked(gtx) {
		app.tools.toggleSide(app, base.Left)
	}

	full := gtx.Dp(app.tools.width[base.Left])

	if app.docked[base.Left] != nil {
		full = gtx.Dp(sidebarFormWidth)
	}

	room := gtx.Constraints.Max.X - gtx.Dp(minMainWidth)
	full = min(full, room)

	if index := app.tools.open[base.Left]; index >= 0 {
		app.tools.shown[base.Left] = index
	}

	target := float32(0)

	if app.tools.open[base.Left] >= 0 && full >= gtx.Dp(minPanelWidth) {
		target = float32(full)
	}

	width := int(ui.Animated(gtx, kit.Key(&chrome.sideToggle, 0), target, kit.Slow))

	if target > 0 && width >= gtx.Dp(minPanelWidth) {
		full = width
	}

	if width <= 0 || app.tools.shown[base.Left] < 0 {
		return Dimensions{}
	}

	height := gtx.Constraints.Max.Y
	defer clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(width-full, 0)).Push(gtx.Ops).Pop()

	if progress := float32(width) / float32(full); progress < 1 {
		defer paint.PushOpacity(gtx.Ops, progress*progress).Pop()
	}

	gtx.Constraints = layout.Exact(image.Pt(full, height))
	tw := app.tools.list[app.tools.shown[base.Left]]

	if shown := app.tools.shown[base.Left] + 1; shown != chrome.sideShown {
		if chrome.sideShown != 0 {
			chrome.sideSwap.Set(0)
		}

		chrome.sideShown = shown
	}

	swap := chrome.sideSwap.Animate(gtx, 1, kit.Slow)

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions { return chrome.sidebarTop(app, gtx) }),
		layout.Flexed(1, func(gtx Context) Dimensions {
			return dockInset(app, layout.Inset{Right: cardMargin, Bottom: cardMargin}).Layout(gtx, func(gtx Context) Dimensions {
				return chrome.island(app, gtx, func(gtx Context) Dimensions {
					if app.docked[base.Left] != nil {
						return layout.Inset{Left: 8, Right: 8, Top: 8}.Layout(gtx, func(gtx Context) Dimensions {
							app.layoutDocked(gtx, base.Left)
							return Dimensions{Size: gtx.Constraints.Max}
						})
					}

					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions {
							return layout.Inset{Left: 14, Right: 14, Top: 10}.Layout(gtx, func(gtx Context) Dimensions { return chrome.searchBar(app, gtx) })
						}),
						layout.Flexed(1, func(gtx Context) Dimensions {
							if swap < 1 {
								defer paint.PushOpacity(gtx.Ops, swap).Pop()
							}

							if tw == base.Tool(app.tools.hosts) {
								return app.tools.hosts.Sidebar(gtx)
							}

							return chrome.toolView(app, gtx, tw)
						}),
					)
				})
			})
		}),
	)

	if app.docked[base.Left] == nil {
		app.tools.resize(app, gtx, base.Left)
		grab := gtx.Dp(resizeGrab)
		edge := full - 1
		area := clip.Rect(image.Rect(edge-grab/2, 0, edge+grab/2, height)).Push(gtx.Ops)
		app.tools.drag[base.Left].Add(gtx.Ops)
		pointer.CursorColResize.Add(gtx.Ops)
		area.Pop()
	}

	return Dimensions{Size: image.Pt(width, height)}
}

func (chrome *chrome) toolView(app *App, gtx Context, tw base.Tool) Dimensions {
	ui := app.kit

	return layout.Inset{Left: 8, Right: 8, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Left: 12, Right: 4, Top: 18, Bottom: 4}.Layout(gtx, func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = gtx.Dp(26)
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx Context) Dimensions {
							return ui.PanelTitle(gtx, tw.Title())
						}),
						layout.Rigid(func(gtx Context) Dimensions { return tw.Actions(gtx) }),
					)
				})
			}),
			layout.Flexed(1, func(gtx Context) Dimensions { return tw.Body(gtx) }),
		)
	})
}

func (chrome *chrome) sidebarTop(app *App, gtx Context) Dimensions {
	th := app.th()
	ui := app.kit
	height := headerHeight

	if app.trafficLights() {
		height += macLogoHeight
	}

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
	gtx.Constraints = layout.Exact(size)
	moveArea(gtx, size)

	layout.Inset{Left: 6, Right: 16, Top: height - headerHeight + titleTop}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(titleButton)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.IconButtonSized(gtx, &chrome.sideToggle, icons.SidebarLeftClose, false, titleButton, titleIcon, th.TextFaint)
			}),
		)
	})

	return Dimensions{Size: size}
}

func (chrome *chrome) island(app *App, gtx Context, body layout.Widget) Dimensions {
	th := app.th()
	size := gtx.Constraints.Max
	area := image.Rectangle{Max: size}
	radius := gtx.Dp(th.RadiusLarge)

	if th.Chrome.Docked {
		kit.Rect(gtx, area, th.Panel)
		gtx.Constraints = layout.Exact(size)
		body(gtx)
		return Dimensions{Size: size}
	}

	kit.RRect(gtx, area, radius, th.Editor)
	content := clip.UniformRRect(area, radius).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(size)
	body(gtx)
	content.Pop()
	kit.Border(gtx, area, radius, 1, th.Border)
	return Dimensions{Size: size}
}

const formSheetGap = unit.Dp(8)

func (chrome *chrome) formIsland(app *App, gtx Context, body layout.Widget) Dimensions {
	if !app.th().Chrome.Docked {
		return chrome.island(app, gtx, body)
	}

	th := app.th()
	full := gtx.Constraints.Max
	gap := gtx.Dp(formSheetGap)
	radius := gtx.Dp(th.RadiusLarge)
	sheet := clip.RRect{Rect: image.Rect(gap, 0, full.X+radius, full.Y+radius), NW: radius}
	paint.FillShape(gtx.Ops, th.Editor, sheet.Op(gtx.Ops))
	content := sheet.Push(gtx.Ops)
	offset := op.Offset(image.Pt(gap, 0)).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(image.Pt(full.X-gap, full.Y))
	body(gtx)
	offset.Pop()
	content.Pop()
	paint.FillShape(gtx.Ops, th.Divider, clip.Stroke{Path: sheet.Path(gtx.Ops), Width: float32(gtx.Dp(dockLine))}.Op())
	return Dimensions{Size: full}
}
