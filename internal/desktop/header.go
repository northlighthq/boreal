package desktop

import (
	"image"
	"image/color"

	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/titlebar"
)

var closeHover = color.NRGBA{R: 0xc4, G: 0x2b, B: 0x1c, A: 0xff}

func (chrome *chrome) header(app *App, gtx Context) Dimensions {
	th := app.th()
	ui := app.kit
	chrome.handleHeader(app, gtx)

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(headerHeight))
	gtx.Constraints = layout.Exact(size)
	moveArea(gtx, size)

	pane := app.ws.activePane()
	icon := func(clk *widget.Clickable, ic *icons.Icon, label, shortcut string) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			dims := ui.IconButtonSized(gtx, clk, ic, false, titleButton, titleIcon, th.TextMuted)
			chrome.buttonTip(app, gtx, clk, dims.Size, label, shortcut, kit.TipBelowEnd)
			return dims
		})
	}

	children := []layout.FlexChild{}
	chrome.stripX = 0
	leading := func(child layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			dims := child(gtx)
			chrome.stripX += dims.Size.X
			return dims
		})
	}

	if app.tools.open[base.Left] < 0 {
		children = append(children,
			leading(app.trafficLightsGap),
			leading(func(gtx Context) Dimensions {
				dims := ui.IconButtonSized(gtx, &chrome.sideToggle, icons.SidebarLeftOpen, false, titleButton, titleIcon, th.TextMuted)
				chrome.buttonTip(app, gtx, &chrome.sideToggle, dims.Size, "Show sidebar", "", kit.TipBelowStart)
				return dims
			}),
			leading(kit.Gap(8)),
		)
	}

	children = append(children,
		layout.Flexed(1, func(gtx Context) Dimensions { return chrome.tabStrip(app, gtx) }),
		layout.Rigid(kit.Gap(8)),
	)

	if pane != nil {
		children = append(children, icon(&chrome.splitR, icons.SplitRight, "Split right", "Ctrl+Shift+D"), icon(&chrome.splitD, icons.SplitDown, "Split down", "Ctrl+Shift+E"))
	}

	if app.docked[base.Right] != nil {
		panelIcon := icons.SidebarRightOpen

		if app.tools.open[base.Right] >= 0 {
			panelIcon = icons.SidebarRightClose
		}

		children = append(children, icon(&chrome.toolPanel, panelIcon, "Toggle side panel", ""))
	}

	children = append(children,
		layout.Rigid(func(gtx Context) Dimensions {
			if titlebar.Native {
				return Dimensions{}
			}

			size := image.Pt(gtx.Dp(17), gtx.Dp(16))
			kit.Rect(gtx, image.Rect(gtx.Dp(8), 0, gtx.Dp(9), size.Y), th.Divider)
			return Dimensions{Size: size}
		}),
		layout.Rigid(func(gtx Context) Dimensions { return chrome.windowControls(app, gtx) }),
	)

	left := unit.Dp(12)

	if app.tools.open[base.Left] < 0 {
		left = 0
	}

	layout.Inset{Left: left, Right: 8, Top: headerHeight - tabHeight}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(tabHeight)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
	return Dimensions{Size: size}
}

func (chrome *chrome) handleHeader(app *App, gtx Context) {
	if chrome.minimize.Clicked(gtx) {
		app.win.Perform(system.ActionMinimize)
	}

	if chrome.maximize.Clicked(gtx) {
		if app.maximized {
			app.win.Perform(system.ActionUnmaximize)
		} else {
			app.win.Perform(system.ActionMaximize)
		}
	}

	if chrome.close.Clicked(gtx) {
		app.win.Perform(system.ActionClose)
	}

	if chrome.splitR.Clicked(gtx) {
		app.ws.split(app, true)
	}

	if chrome.splitD.Clicked(gtx) {
		app.ws.split(app, false)
	}

	if chrome.toolPanel.Clicked(gtx) {
		app.tools.toggleSide(app, base.Right)
	}
}

func (chrome *chrome) searchBar(app *App, gtx Context) Dimensions {
	ui := app.kit
	th := app.th()

	return chrome.search.Layout(gtx, func(gtx Context) Dimensions {
		width := gtx.Constraints.Max.X
		height := gtx.Dp(32)
		size := image.Pt(width, height)
		area := image.Rectangle{Max: size}
		radius := gtx.Dp(th.RadiusSmall)

		hv := ui.Hover(gtx, kit.Key(&chrome.search, 0), chrome.search.Hovered())
		fill := kit.Lerp(kit.Fade(th.Hover, 1.4), th.Selection, hv)

		if th.SearchOutlined {
			fill = kit.Lerp(th.Field, th.Selection, hv)
		}
		kit.RRect(gtx, area, radius, fill)

		if th.SearchOutlined {
			kit.Border(gtx, area, radius, 1, kit.Lerp(th.FieldLine, th.TextFaint, hv))
		}

		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 6, Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return icons.Search.Layout(gtx, 16, th.TextMuted) }),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = height
					return layout.W.Layout(gtx, func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 1}, "Search…")
					})
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, keys.Label("Ctrl+Shift+P"))
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})
}

func (chrome *chrome) windowButton(app *App, gtx Context, clk *widget.Clickable, ic *icons.Icon, isClose bool) Dimensions {
	th := app.th()

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		size := image.Pt(gtx.Dp(windowButtonWidth), gtx.Dp(32))
		area := image.Rectangle{Max: size}
		radius := gtx.Dp(th.RadiusSmall)
		fg := th.TextMuted

		switch {
		case isClose && clk.Hovered():
			kit.RRect(gtx, area, radius, closeHover)
			fg = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
		case clk.Hovered():
			kit.RRect(gtx, area, radius, th.Hover)
			fg = th.Text
		}

		gtx.Constraints = layout.Exact(size)
		layout.Center.Layout(gtx, func(gtx Context) Dimensions { return ic.Layout(gtx, 16, fg) })
		return Dimensions{Size: size}
	})
}

func (app *App) trafficLights() bool {
	return titlebar.Native && !app.fullscreen
}

func (app *App) trafficLightsGap(gtx Context) Dimensions {
	if !app.trafficLights() {
		return Dimensions{}
	}

	return Dimensions{Size: image.Pt(gtx.Dp(titlebar.Width), 0)}
}

func (chrome *chrome) windowControls(app *App, gtx Context) Dimensions {
	if titlebar.Native {
		return Dimensions{}
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			dims := chrome.windowButton(app, gtx, &chrome.minimize, icons.Minimize, false)
			chrome.buttonTip(app, gtx, &chrome.minimize, dims.Size, "Minimize", "", kit.TipBelowEnd)
			return dims
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			ic := icons.Maximize

			if app.maximized {
				ic = icons.Restore
			}

			dims := chrome.windowButton(app, gtx, &chrome.maximize, ic, false)
			chrome.buttonTip(app, gtx, &chrome.maximize, dims.Size, maximizeLabel(app.maximized), "", kit.TipBelowEnd)
			return dims
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			dims := chrome.windowButton(app, gtx, &chrome.close, icons.WindowClose, true)
			chrome.buttonTip(app, gtx, &chrome.close, dims.Size, "Close", "", kit.TipBelowEnd)
			return dims
		}),
	)
}

func maximizeLabel(maximized bool) string {
	if maximized {
		return "Restore"
	}

	return "Maximize"
}
