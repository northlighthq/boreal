package desktop

import (
	"image"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/forwards"
	"github.com/northlighthq/windgate/internal/desktop/hosts"
	"github.com/northlighthq/windgate/internal/desktop/keychain"
	"github.com/northlighthq/windgate/internal/desktop/knownhosts"
	"github.com/northlighthq/windgate/internal/desktop/sftp"
	"github.com/northlighthq/windgate/internal/desktop/snippets"
)

const (
	panelHeaderHeight = unit.Dp(40)
	minPanelWidth     = unit.Dp(200)
	minMainWidth      = unit.Dp(420)
	maxPanelWidth     = unit.Dp(560)
	rightPanelWidth   = unit.Dp(340)
	resizeGrab        = unit.Dp(6)
	sidebarHidden     = "none"
)

type tools struct {
	list     []base.Tool
	rows     []kit.Row
	open     [2]int
	shown    [2]int
	width    [2]unit.Dp
	hide     [2]widget.Clickable
	drag     [2]gesture.Drag
	swap     [2]kit.Anim
	swapFrom [2]int
	dragX    [2]float32
	leaving  [2]base.Modal

	hosts    *hosts.Panel
	keys     *keychain.Panel
	forwards *forwards.Panel
	snippets *snippets.Panel
	known    *knownhosts.Panel
	sftp     *sftp.Panel
}

func (tools *tools) init(app *App) {
	tools.hosts = hosts.New(app)
	tools.keys = keychain.New(app)
	tools.forwards = forwards.New(app)
	tools.snippets = snippets.New(app)
	tools.known = knownhosts.New(app)
	tools.sftp = sftp.New(app)

	tools.list = []base.Tool{tools.hosts, tools.keys, tools.forwards, tools.snippets, tools.known, tools.sftp}
	tools.rows = make([]kit.Row, len(tools.list))
	tools.open = [2]int{-1, -1}
	tools.shown = [2]int{-1, -1}
	tools.width = [2]unit.Dp{unit.Dp(app.settings.SidebarWidth), rightPanelWidth}

	if app.settings.SidebarOpen != sidebarHidden {
		tools.open[base.Left] = 0
	}

	tools.refresh(app)
}

func (tools *tools) refresh(app *App) {
	for _, tool := range tools.list {
		tool.Refresh()
	}
}

func (tools *tools) toggleIndex(app *App, index int) {
	if index < 0 || index >= len(tools.list) {
		return
	}

	left := base.Left

	if tools.open[left] == index {
		tools.open[left] = -1
		app.ws.focusActive()
	} else {
		tools.open[left] = index
	}

	tools.saveOpen(app)
}

func (tools *tools) show(app *App, tool base.Tool) {
	for index, candidate := range tools.list {
		if candidate == tool {
			tools.open[base.Left] = index
		}
	}

	tools.saveOpen(app)
}

func (tools *tools) saveOpen(app *App) {
	app.settings.SidebarOpen = "hosts"

	if tools.open[base.Left] < 0 {
		app.settings.SidebarOpen = sidebarHidden
	}
}

func (tools *tools) toggleSide(app *App, side base.Side) {
	if tools.open[side] >= 0 {
		tools.open[side] = -1
		tools.saveOpen(app)
		app.ws.focusActive()
		return
	}

	if side == base.Right && app.docked[base.Right] == nil {
		return
	}

	index := tools.shown[side]

	if index < 0 {
		for next, tool := range tools.list {
			if tool.Side() == side {
				index = next
				break
			}
		}
	}

	tools.open[side] = index
	tools.saveOpen(app)
}

func (tools *tools) panel(app *App, gtx Context, side base.Side) Dimensions {
	th := app.th()
	ui := app.kit

	if tools.hide[side].Clicked(gtx) {
		app.undock(side)
		tools.open[side] = -1
		tools.saveOpen(app)
		app.ws.focusActive()
	}

	if side == base.Right && app.docked[base.Right] == nil {
		tools.open[side] = -1

		if tools.leaving[side] == nil {
			return Dimensions{}
		}
	}

	if index := tools.open[side]; index >= 0 {
		tools.shown[side] = index
	}

	full := gtx.Dp(tools.width[side])

	if gtx.Constraints.Max.X-full < gtx.Dp(minMainWidth) {
		full = gtx.Constraints.Max.X
	}

	target := float32(0)

	if tools.open[side] >= 0 {
		target = float32(full)
	}

	width := int(ui.Animated(gtx, kit.Key(&tools.width[side], 0), target, kit.Slow))

	if width <= 0 || tools.shown[side] < 0 {
		tools.leaving[side] = nil
		return Dimensions{}
	}

	tw := tools.list[tools.shown[side]]
	height := gtx.Constraints.Max.Y

	if tools.swapFrom[side] != tools.shown[side]+1 {
		tools.swapFrom[side] = tools.shown[side] + 1
		tools.swap[side].Set(0)
	}

	fade := tools.swap[side].Animate(gtx, 1, kit.Slow)
	outer := image.Pt(width, height)

	defer clip.Rect{Max: outer}.Push(gtx.Ops).Pop()

	if progress := float32(width) / float32(full); progress < 1 {
		defer paint.PushOpacity(gtx.Ops, progress*progress).Pop()
	}
	panel := image.Rect(0, 0, full, height)

	header := func(gtx Context) Dimensions {
		return layout.Inset{Left: 12, Right: 4, Top: 6, Bottom: 4}.Layout(gtx, func(gtx Context) Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(26)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, tw.Title())
				}),
				layout.Rigid(func(gtx Context) Dimensions { return tw.Actions(gtx) }),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &tools.hide[side], icons.Close, false, 26, 16, th.TextMuted)
				}),
			)
		})
	}

	nested := gtx
	nested.Constraints = layout.Exact(panel.Size())
	layout.Flex{Axis: layout.Vertical}.Layout(nested,
		layout.Flexed(1, func(gtx Context) Dimensions {
			return dockInset(app, layout.Inset{Left: cardMargin, Right: cardMargin, Bottom: cardMargin}).Layout(gtx, func(gtx Context) Dimensions {
				if side == base.Right && app.docked[base.Right] != nil {
					return app.chrome.formIsland(app, gtx, func(gtx Context) Dimensions {
						return dockedFormInset(app).Layout(gtx, func(gtx Context) Dimensions {
							app.layoutDocked(gtx, base.Right)
							return Dimensions{Size: gtx.Constraints.Max}
						})
					})
				}

				if leaving := tools.leaving[side]; side == base.Right && leaving != nil {
					return app.chrome.formIsland(app, gtx, func(gtx Context) Dimensions {
						return dockedFormInset(app).Layout(gtx, func(gtx Context) Dimensions {
							leaving.Layout(gtx.Disabled())
							return Dimensions{Size: gtx.Constraints.Max}
						})
					})
				}

				defer paint.PushOpacity(gtx.Ops, fade).Pop()
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(header),
					layout.Flexed(1, func(gtx Context) Dimensions { return tw.Body(gtx) }),
				)
			})
		}),
	)

	if th.Chrome.Docked {
		lineX := 0

		if side == base.Left {
			lineX = full - gtx.Dp(dockLine)
		}

		if side == base.Left || app.docked[base.Right] == nil {
			kit.Rect(gtx, image.Rect(lineX, 0, lineX+gtx.Dp(dockLine), height), th.Divider)
		}
	}

	edge := full - 1

	if side == base.Right {
		edge = 0
	}

	tools.resize(app, gtx, side)
	grab := gtx.Dp(resizeGrab)
	area := clip.Rect(image.Rect(edge-grab/2, 0, edge+grab/2, height)).Push(gtx.Ops)
	tools.drag[side].Add(gtx.Ops)
	pointer.CursorColResize.Add(gtx.Ops)
	area.Pop()

	return Dimensions{Size: outer}
}

const (
	dockedFormSide = unit.Dp(20)
	dockedFormTop  = unit.Dp(14)
)

func (tools *tools) resize(app *App, gtx Context, side base.Side) {
	for {
		pointerEvent, ok := tools.drag[side].Update(gtx.Metric, gtx.Source, gesture.Horizontal)

		if !ok {
			break
		}

		switch pointerEvent.Kind {
		case pointer.Press:
			tools.dragX[side] = pointerEvent.Position.X
		case pointer.Drag:
			delta := (pointerEvent.Position.X - tools.dragX[side]) / gtx.Metric.PxPerDp

			if side == base.Right {
				delta = -delta
			} else {
				tools.dragX[side] = pointerEvent.Position.X
			}

			width := tools.width[side] + unit.Dp(delta)
			tools.width[side] = min(max(width, minPanelWidth), maxPanelWidth)

			if side == base.Left {
				app.settings.SidebarWidth = float32(tools.width[side])
			}
		}
	}
}

func (tools *tools) indexOf(tool base.Tool) int {
	for index, candidate := range tools.list {
		if candidate == tool {
			return index
		}
	}

	return -1
}

func (app *App) OpenDocked(side base.Side, modal base.Modal) {
	docker, ok := modal.(base.Docker)

	if !ok {
		app.Open(modal)
		return
	}

	app.palette.Close()
	docker.Dialog().Docked = true
	app.docked[side] = modal

	if app.tools.open[side] >= 0 {
		return
	}

	if side == base.Left {
		app.tools.open[base.Left] = 0
		app.tools.saveOpen(app)
		return
	}

	app.tools.toggleSide(app, base.Right)
}

func (app *App) OpenIn(tool base.Tool, modal base.Modal) {
	app.tools.show(app, tool)
	app.OpenDocked(base.Right, modal)
}

func (app *App) undock(side base.Side) {
	if side == base.Right && app.docked[side] != nil {
		app.tools.leaving[side] = app.docked[side]
	}

	app.docked[side] = nil
}

func (app *App) layoutDocked(gtx Context, side base.Side) bool {
	modal := app.docked[side]

	if modal == nil {
		return false
	}

	if modal.Layout(gtx) {
		app.undock(side)
		app.ws.focusActive()
	}

	return true
}

func dockedFormInset(app *App) layout.Inset {
	if app.th().Chrome.Docked {
		return layout.Inset{Left: dockedFormSide, Right: dockedFormSide, Top: dockedFormTop}
	}

	return layout.Inset{Left: 8, Right: 8, Top: 8}
}
