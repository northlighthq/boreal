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

func (c *chrome) header(a *App, gtx C) D {
	th := a.th()
	k := a.kit
	c.handleHeader(a, gtx)

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(headerHeight))
	gtx.Constraints = layout.Exact(size)
	moveArea(gtx, size)

	pane := a.ws.activePane()
	icon := func(clk *widget.Clickable, ic *icons.Icon, label, shortcut string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			dims := k.IconButtonSized(gtx, clk, ic, false, titleButton, titleIcon, th.TextMuted)
			c.buttonTip(a, gtx, clk, dims.Size, label, shortcut, kit.TipBelowEnd)
			return dims
		})
	}

	children := []layout.FlexChild{}
	c.stripX = 0
	leading := func(child layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			dims := child(gtx)
			c.stripX += dims.Size.X
			return dims
		})
	}

	if a.tools.open[base.Left] < 0 {
		children = append(children,
			leading(a.trafficLightsGap),
			leading(func(gtx C) D {
				dims := k.IconButtonSized(gtx, &c.sideToggle, icons.SidebarLeftOpen, false, titleButton, titleIcon, th.TextMuted)
				c.buttonTip(a, gtx, &c.sideToggle, dims.Size, "Show sidebar", "", kit.TipBelowStart)
				return dims
			}),
			leading(kit.Gap(8)),
		)
	}

	children = append(children,
		layout.Flexed(1, func(gtx C) D { return c.tabStrip(a, gtx) }),
		layout.Rigid(kit.Gap(8)),
	)

	if pane != nil {
		children = append(children, icon(&c.splitR, icons.SplitRight, "Split right", "Ctrl+Shift+D"), icon(&c.splitD, icons.SplitDown, "Split down", "Ctrl+Shift+E"))
	}

	if a.docked[base.Right] != nil {
		panelIcon := icons.SidebarRightOpen

		if a.tools.open[base.Right] >= 0 {
			panelIcon = icons.SidebarRightClose
		}

		children = append(children, icon(&c.toolPanel, panelIcon, "Toggle side panel", ""))
	}

	children = append(children,
		layout.Rigid(func(gtx C) D {
			if titlebar.Native {
				return D{}
			}

			size := image.Pt(gtx.Dp(17), gtx.Dp(16))
			kit.Rect(gtx, image.Rect(gtx.Dp(8), 0, gtx.Dp(9), size.Y), th.Divider)
			return D{Size: size}
		}),
		layout.Rigid(func(gtx C) D { return c.windowControls(a, gtx) }),
	)

	left := unit.Dp(12)

	if a.tools.open[base.Left] < 0 {
		left = 0
	}

	layout.Inset{Left: left, Right: 8, Top: headerHeight - tabHeight}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(tabHeight)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
	return D{Size: size}
}

func (c *chrome) handleHeader(a *App, gtx C) {
	if c.minimize.Clicked(gtx) {
		a.win.Perform(system.ActionMinimize)
	}

	if c.maximize.Clicked(gtx) {
		if a.maximized {
			a.win.Perform(system.ActionUnmaximize)
		} else {
			a.win.Perform(system.ActionMaximize)
		}
	}

	if c.close.Clicked(gtx) {
		a.win.Perform(system.ActionClose)
	}

	if c.splitR.Clicked(gtx) {
		a.ws.split(a, true)
	}

	if c.splitD.Clicked(gtx) {
		a.ws.split(a, false)
	}

	if c.toolPanel.Clicked(gtx) {
		a.tools.toggleSide(a, base.Right)
	}
}

func (c *chrome) searchBar(a *App, gtx C) D {
	k := a.kit
	th := a.th()

	return c.search.Layout(gtx, func(gtx C) D {
		w := gtx.Constraints.Max.X
		h := gtx.Dp(32)
		size := image.Pt(w, h)
		r := image.Rectangle{Max: size}
		radius := gtx.Dp(th.RadiusSmall)

		hv := k.Hover(gtx, kit.Key(&c.search, 0), c.search.Hovered())
		fill := kit.Lerp(kit.Fade(th.Hover, 1.4), th.Selection, hv)

		if th.SearchOutlined {
			fill = kit.Lerp(th.Field, th.Selection, hv)
		}
		kit.RRect(gtx, r, radius, fill)

		if th.SearchOutlined {
			kit.Border(gtx, r, radius, 1, kit.Lerp(th.FieldLine, th.TextFaint, hv))
		}

		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return icons.Search.Layout(gtx, 16, th.TextMuted) }),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx C) D {
					gtx.Constraints.Min.Y = h
					return layout.W.Layout(gtx, func(gtx C) D {
						return k.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 1}, "Search…")
					})
				}),
				layout.Rigid(func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, keys.Label("Ctrl+Shift+P"))
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return D{Size: size}
	})
}

func (c *chrome) windowButton(a *App, gtx C, clk *widget.Clickable, ic *icons.Icon, isClose bool) D {
	th := a.th()

	return clk.Layout(gtx, func(gtx C) D {
		size := image.Pt(gtx.Dp(windowButtonWidth), gtx.Dp(32))
		r := image.Rectangle{Max: size}
		radius := gtx.Dp(th.RadiusSmall)
		fg := th.TextMuted

		switch {
		case isClose && clk.Hovered():
			kit.RRect(gtx, r, radius, closeHover)
			fg = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
		case clk.Hovered():
			kit.RRect(gtx, r, radius, th.Hover)
			fg = th.Text
		}

		gtx.Constraints = layout.Exact(size)
		layout.Center.Layout(gtx, func(gtx C) D { return ic.Layout(gtx, 16, fg) })
		return D{Size: size}
	})
}

func (a *App) trafficLights() bool {
	return titlebar.Native && !a.fullscreen
}

func (a *App) trafficLightsGap(gtx C) D {
	if !a.trafficLights() {
		return D{}
	}

	return D{Size: image.Pt(gtx.Dp(titlebar.Width), 0)}
}

func (c *chrome) windowControls(a *App, gtx C) D {
	if titlebar.Native {
		return D{}
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			dims := c.windowButton(a, gtx, &c.minimize, icons.Minimize, false)
			c.buttonTip(a, gtx, &c.minimize, dims.Size, "Minimize", "", kit.TipBelowEnd)
			return dims
		}),
		layout.Rigid(func(gtx C) D {
			ic := icons.Maximize

			if a.maximized {
				ic = icons.Restore
			}

			dims := c.windowButton(a, gtx, &c.maximize, ic, false)
			c.buttonTip(a, gtx, &c.maximize, dims.Size, maximizeLabel(a.maximized), "", kit.TipBelowEnd)
			return dims
		}),
		layout.Rigid(func(gtx C) D {
			dims := c.windowButton(a, gtx, &c.close, icons.WindowClose, true)
			c.buttonTip(a, gtx, &c.close, dims.Size, "Close", "", kit.TipBelowEnd)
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
