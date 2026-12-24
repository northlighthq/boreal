package desktop

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/mark"
	"github.com/northlighthq/windgate/internal/common/metrics"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/titlebar"
)

const (
	sidebarWidth        = unit.Dp(260)
	sidebarFormWidth    = unit.Dp(330)
	sidebarTopHeight    = unit.Dp(60)
	macLogoHeight       = unit.Dp(40)
	headerHeight        = unit.Dp(52)
	cardMargin          = unit.Dp(8)
	dockLine            = unit.Dp(1)
	windowButtonWidth   = unit.Dp(38)
	titleButton         = unit.Dp(28)
	titleIcon           = unit.Dp(16)
	titleTop            = headerHeight - tabHeight + (tabHeight-titleButton)/2
	navRowHeight        = unit.Dp(32)
	homeButtonSize      = unit.Dp(36)
	homeButtonPadding   = unit.Dp(10)
	railIndicatorWidth  = unit.Dp(2)
	railIndicatorHeight = unit.Dp(18)
)

var closeHover = color.NRGBA{R: 0xc4, G: 0x2b, B: 0x1c, A: 0xff}

type chrome struct {
	tipOff     *kit.Row
	sideToggle widget.Clickable
	sideShown  int
	sideSwap   kit.Anim
	home       kit.Row
	settings   kit.Row
	upgrade    kit.Row

	search     widget.Clickable
	newTab     widget.Clickable
	newTabMenu kit.Menu
	newTabTag  bool
	newTabAt   image.Point
	moreTabs   widget.Clickable
	metrics    metrics.Bar
	tabMenu    kit.Menu
	hiddenTabs []int
	tabCtx     kit.Menu
	ctxTab     *Tab
	renaming   *Tab
	rename     kit.InlineEdit
	tabPos     map[*Tab][2]int
	stripX     int
	stripSpan  int
	settingsX  int
	settingsW  int
	sheetSize  image.Point
	strip      tabStrip
	splitR     widget.Clickable
	splitD     widget.Clickable
	toolPanel  widget.Clickable
	minimize   widget.Clickable
	maximize   widget.Clickable
	close      widget.Clickable
}

func (chrome *chrome) shell(app *App, gtx Context) Dimensions {
	th := app.th()
	kit.Fill(gtx, th.Window)

	left := 0
	size := gtx.Constraints.Max
	dims := layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			dims := chrome.activityBar(app, gtx)
			left += dims.Size.X
			return dims
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			dims := chrome.sidebar(app, gtx)
			left += dims.Size.X
			return dims
		}),
		layout.Flexed(1, func(gtx Context) Dimensions { return chrome.main(app, gtx) }),
	)
	app.palette.Area = image.Rect(left, gtx.Dp(headerHeight), size.X, size.Y)
	return dims
}

type activityItem struct {
	index int
	icon  *icons.Icon
}

func (tools *tools) activity() []activityItem {
	return []activityItem{
		{tools.indexOf(tools.hosts), icons.LucideServer},
		{tools.indexOf(tools.sftp), icons.LucideFolder},
		{tools.indexOf(tools.snippets), icons.LucideCode},
		{tools.indexOf(tools.keys), icons.LucideKey},
		{tools.indexOf(tools.forwards), icons.LucideCable},
		{tools.indexOf(tools.known), icons.LucideFingerprint},
	}
}

func (chrome *chrome) activityBar(app *App, gtx Context) Dimensions {
	chrome.handleNav(app, gtx)

	height := gtx.Constraints.Max.Y
	width := gtx.Dp(app.th().RailWidth)
	size := image.Pt(width, height)
	gtx.Constraints = layout.Exact(size)

	top := gtx.Dp(headerHeight)

	if app.trafficLights() {
		top += gtx.Dp(macLogoHeight)
	}

	moveArea(gtx, image.Pt(width, top))

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(width, top))
			home := homeBox(gtx, app.th())
			defer op.Offset(image.Pt((width-home.X)/2, top-gtx.Dp(headerHeight)+titleLine(gtx)-home.Y/2)).Push(gtx.Ops).Pop()
			chrome.homeButton(app, gtx)
			return Dimensions{Size: image.Pt(width, top)}
		}),
		layout.Rigid(kit.Gap(app.th().RailGroupGap)),
		layout.Rigid(func(gtx Context) Dimensions {
			var items []layout.FlexChild

			for _, it := range app.tools.activity() {
				index := it.index
				tw := app.tools.list[index]
				active := app.tools.open[base.Left] == index && app.docked[base.Left] == nil
				items = append(items, layout.Rigid(func(gtx Context) Dimensions {
					return chrome.activityButton(app, gtx, &app.tools.rows[index], it.icon, tw.Title(), toolShortcut(index), active, false)
				}))
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
		}),
		layout.Flexed(1, func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(0, gtx.Constraints.Min.Y)} }),
		layout.Rigid(func(gtx Context) Dimensions {
			label := upgradeLabel(app.Update())

			if label == "" {
				return Dimensions{}
			}

			return chrome.activityButton(app, gtx, &chrome.upgrade, icons.Download, label, "", false, true)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
				return chrome.activityButton(app, gtx, &chrome.settings, icons.LucideGear, "Settings", settingsShortcut, false, false)
			})
		}),
	)

	return Dimensions{Size: size}
}

func titleLine(gtx Context) int {
	return gtx.Dp(titleTop) + gtx.Dp(titleButton)/2
}

func (chrome *chrome) homeButton(app *App, gtx Context) Dimensions {
	ui := app.kit

	if ev := chrome.home.Update(gtx); ev.Click {
		app.ws.show(-1)
	}

	size := homeBox(gtx, ui.Th)
	nested := gtx
	nested.Constraints = layout.Exact(size)
	ui.Row(nested, &chrome.home, kit.RowOpts{Height: homeButtonSize, Plain: true}, func(gtx Context) Dimensions { return Dimensions{} })

	logoSize := mark.IconSize(ui.Th.Name)
	logo := mark.Size(gtx, ui.Th.Name, logoSize)
	off := op.Offset(image.Pt((size.X-logo.X)/2, (size.Y-logo.Y)/2)).Push(gtx.Ops)
	mark.Layout(gtx, ui.Th.Name, logoSize)
	off.Pop()

	if chrome.home.Hovered() {
		chrome.tooltip(app, gtx, size, "Home", "")
	}

	return Dimensions{Size: size}
}

func homeBox(gtx Context, th *theme.Theme) image.Point {
	box := gtx.Dp(homeButtonSize)
	logo := mark.Size(gtx, th.Name, mark.IconSize(th.Name))

	return image.Pt(max(box, logo.X+gtx.Dp(homeButtonPadding)), box)
}

func (chrome *chrome) activityButton(app *App, gtx Context, row *kit.Row, ic *icons.Icon, label, shortcut string, active, lit bool) Dimensions {
	ui := app.kit
	th := app.th()
	width := gtx.Dp(app.th().RailWidth)
	height := gtx.Dp(th.RailItemHeight)
	size := image.Pt(width, height)

	hv := ui.Hover(gtx, kit.Key(row, 9), row.Hovered())
	on := ui.Animated(gtx, kit.Key(row, 10), kit.B2F(active), kit.Fast)
	fg := kit.Lerp(kit.Lerp(th.TextFaint, th.Text, hv), th.Text, on)

	if lit {
		fg = th.Accent
	}

	nested := gtx
	nested.Constraints = layout.Exact(size)
	ui.Row(nested, row, kit.RowOpts{Height: th.RailItemHeight, Plain: true}, func(gtx Context) Dimensions { return Dimensions{} })

	if bg := kit.Lerp(kit.Fade(th.Hover, hv), th.Selection, on); bg.A > 0 && !th.PlainIcons {
		box := gtx.Dp(36)
		x, y := (width-box)/2, (height-box)/2
		kit.RRect(gtx, image.Rect(x, y, x+box, y+box), gtx.Dp(th.Radius), bg)
	}

	if th.RailIndicator && on > 0 {
		bar := gtx.Dp(railIndicatorHeight)
		y := (height - bar) / 2
		kit.RRect(gtx, image.Rect(0, y, gtx.Dp(railIndicatorWidth), y+bar), gtx.Dp(railIndicatorWidth), kit.Fade(th.Text, on))
	}

	px := gtx.Dp(20)
	off := op.Offset(image.Pt((width-px)/2, (height-px)/2)).Push(gtx.Ops)
	ic.Layout(gtx, 20, fg)
	off.Pop()

	if !row.Hovered() && chrome.tipOff == row {
		chrome.tipOff = nil
	}

	if row.Hovered() && chrome.tipOff != row {
		chrome.tooltip(app, gtx, size, label, shortcut)
	}

	return Dimensions{Size: size}
}

func (chrome *chrome) tooltip(app *App, gtx Context, anchor image.Point, label, shortcut string) {
	app.kit.Tooltip(gtx, anchor, label, shortcut, kit.TipRight)
}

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

	if index := app.tools.open[base.Left]; index >= 0 {
		app.tools.shown[base.Left] = index
	}

	target := float32(0)

	if app.tools.open[base.Left] >= 0 {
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

func (chrome *chrome) handleNav(app *App, gtx Context) {
	if chrome.search.Clicked(gtx) {
		app.palette.Show()
	}

	if ev := chrome.upgrade.Update(gtx); ev.Click {
		switch app.Update().State {
		case base.UpdateAvailable, base.UpdateFailed:
			app.DownloadUpdate()
		case base.UpdateReady:
			app.RestartToUpdate()
		}
	}

	if ev := chrome.settings.Update(gtx); ev.Click {
		chrome.tipOff = &chrome.settings
		app.OpenSettings()
	}

	for index := range app.tools.list {
		if ev := app.tools.rows[index].Update(gtx); ev.Click {
			chrome.tipOff = &app.tools.rows[index]
			app.docked[base.Left] = nil
			app.tools.toggleIndex(app, index)
		}
	}
}

func (chrome *chrome) card(app *App, gtx Context) Dimensions {
	th := app.th()
	size := gtx.Constraints.Max
	area := image.Rectangle{Max: size}
	radius := gtx.Dp(th.RadiusLarge)
	body := func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions { return app.ws.layout(app, gtx) }),
			layout.Rigid(func(gtx Context) Dimensions { return chrome.statusBar(app, gtx) }),
		)
	}

	if th.Chrome.Docked {
		sheet := clip.RRect{Rect: image.Rect(0, 0, size.X+radius, size.Y+radius), NW: radius}

		if app.docked[base.Right] != nil && app.tools.open[base.Right] >= 0 {
			sheet = clip.RRect{Rect: image.Rect(0, 0, size.X, size.Y+radius), NW: radius, NE: radius}
		}

		chrome.sheetSize = size
		fill := th.Editor

		if app.showingTerminal() {
			fill = th.Background
		}

		if !app.showingTerminal() || !app.termImage.loaded {
			paint.FillShape(gtx.Ops, fill, sheet.Op(gtx.Ops))
		}
		content := sheet.Push(gtx.Ops)

		if app.showingTerminal() {
			app.paintTermImage(gtx, size, gtx.Dp(headerHeight))
		}

		gtx.Constraints = layout.Exact(size)
		body(gtx)
		content.Pop()
		paint.FillShape(gtx.Ops, th.Divider, clip.Stroke{Path: sheet.Path(gtx.Ops), Width: float32(gtx.Dp(dockLine))}.Op())
		return Dimensions{Size: size}
	}

	kit.RRect(gtx, area, radius, th.Editor)
	content := clip.UniformRRect(area, radius).Push(gtx.Ops)

	if app.showingTerminal() {
		app.paintTermImage(gtx, size, 0)
	}

	gtx.Constraints = layout.Exact(size)
	body(gtx)
	content.Pop()
	kit.Border(gtx, area, radius, 1, th.Border)
	return Dimensions{Size: size}
}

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

func (chrome *chrome) main(app *App, gtx Context) Dimensions {
	size := gtx.Constraints.Max
	hh := gtx.Dp(headerHeight)

	rec := op.Record(gtx.Ops)
	hg := gtx
	hg.Constraints = layout.Exact(image.Pt(size.X, hh))
	chrome.header(app, hg)
	header := rec.Stop()

	off := op.Offset(image.Pt(0, hh)).Push(gtx.Ops)
	bg := gtx
	bg.Constraints = layout.Exact(image.Pt(size.X, size.Y-hh))
	layout.Flex{}.Layout(bg,
		layout.Flexed(1, func(gtx Context) Dimensions {
			in := layout.Inset{Bottom: cardMargin, Right: cardMargin}

			if app.tools.open[base.Right] >= 0 {
				in.Right = 0
			}

			return dockInset(app, in).Layout(gtx, func(gtx Context) Dimensions { return chrome.card(app, gtx) })
		}),
		layout.Rigid(func(gtx Context) Dimensions { return app.tools.panel(app, gtx, base.Right) }),
	)
	off.Pop()

	header.Add(gtx.Ops)
	return Dimensions{Size: size}
}

func dockInset(app *App, inset layout.Inset) layout.Inset {
	if app.th().Chrome.Docked {
		return layout.Inset{}
	}

	return inset
}

func upgradeLabel(info base.UpdateInfo) string {
	switch info.State {
	case base.UpdateAvailable:
		return "Update to " + info.Version
	case base.UpdateDownloading:
		return "Downloading update… " + strconv.Itoa(int(info.Progress*100)) + "%"
	case base.UpdateReady:
		return "Restart to update"
	case base.UpdateFailed:
		if info.Version != "" {
			return "Retry update"
		}
	}

	return ""
}

const (
	toolShortcutCount = 6
	settingsShortcut  = "Ctrl+Alt+S"
)

func (chrome *chrome) buttonTip(app *App, gtx Context, clk *widget.Clickable, size image.Point, label, shortcut string, place kit.TipPlacement) {
	if clk.Hovered() {
		app.kit.Tooltip(gtx, size, label, shortcut, place)
	}
}

func maximizeLabel(maximized bool) string {
	if maximized {
		return "Restore"
	}

	return "Maximize"
}

func toolShortcut(index int) string {
	if index < 0 || index >= toolShortcutCount {
		return ""
	}

	return "Alt+" + strconv.Itoa(index+1)
}
