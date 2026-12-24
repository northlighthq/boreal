package desktop

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/avatar"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/metrics"
	"github.com/northlighthq/windgate/internal/desktop/base"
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

type chrome struct {
	tipOff     *kit.Row
	sideToggle widget.Clickable
	sideShown  int
	sideSwap   kit.Anim
	home       kit.Row
	settings   kit.Row
	photo      avatar.Photo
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
