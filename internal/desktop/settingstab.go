package desktop

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/desktop/settings"
)

const (
	settingsTabTitle = "Settings"
	settingsRise     = unit.Dp(14)
	settingsChipMin  = unit.Dp(40)
)

type settingsTab struct {
	page   *settings.Dialog
	appear kit.Anim
	grow   kit.Anim
	track  tabTrack
	slot   int
	placed bool
	shown  bool

	closing bool
	lit     bool

	row   widget.Clickable
	close widget.Clickable
}

func (app *App) OpenSettings() {
	app.palette.Close()

	if app.settingsTab.page == nil {
		app.settingsTab.page = settings.New(app)
		app.settingsTab.grow.Set(0)
		app.settingsTab.appear.Set(0)
		app.settingsTab.slot, app.settingsTab.placed = len(app.ws.tabs), true
	}

	app.revealSettings()
}

func (app *App) revealSettings() {
	app.settingsTab.shown, app.settingsTab.closing = true, false
}

func (app *App) settingsPage(gtx Context) Dimensions {
	kit.Fill(gtx, app.th().Editor)
	return app.paintSettings(gtx, app.settingsTab.appear.Animate(gtx, 1, kit.Slow))
}

func (app *App) settingsExit(gtx Context) float32 {
	if app.settingsTab.page == nil {
		return 0
	}

	return app.settingsTab.appear.Leave(gtx, 0, kit.Slow)
}

func (app *App) paintSettings(gtx Context, shown float32) Dimensions {
	rise := int(float32(gtx.Dp(settingsRise)) * (1 - shown))
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	defer op.Offset(image.Pt(0, rise)).Push(gtx.Ops).Pop()
	return app.settingsTab.page.Page(gtx)
}

func (app *App) settingsChipWidth(gtx Context, full int) int {
	if app.settingsTab.page == nil {
		return 0
	}

	if !app.settingsTab.closing {
		return int(float32(full) * app.settingsTab.grow.Animate(gtx, 1, kit.Slow))
	}

	width := int(float32(full) * app.settingsTab.grow.Leave(gtx, 0, kit.Slow))

	if width <= 0 {
		app.settingsTab = settingsTab{}
	}

	return width
}

func (app *App) settingsSlot() int {
	if !app.settingsTab.placed {
		return len(app.ws.tabs)
	}

	return min(max(app.settingsTab.slot, 0), len(app.ws.tabs))
}

func (chrome *chrome) settingsEvents(app *App, gtx Context, width int) {
	tr := &app.settingsTab.track

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tr, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})

		if !ok {
			break
		}

		pointerEvent, isPointer := ev.(pointer.Event)

		if !isPointer {
			continue
		}

		switch pointerEvent.Kind {
		case pointer.Press:
			if pointerEvent.Buttons.Contain(pointer.ButtonPrimary) {
				tr.press(pointerEvent)
			}
		case pointer.Drag:
			if tr.down && tr.follow(gtx, pointerEvent) {
				app.settingsTab.slot = chrome.slotAt(app, tr.center(width))
				gtx.Execute(op.InvalidateCmd{})
			}
		case pointer.Release, pointer.Cancel:
			tr.down, tr.dragging = false, false
		}
	}
}

func (chrome *chrome) slotAt(app *App, center float32) int {
	slot := 0

	for index, tab := range app.ws.tabs {
		place, ok := chrome.tabPos[tab]

		if ok && float32(place[0]+place[1]/2) < center {
			slot = index + 1
		}
	}

	return slot
}

func (chrome *chrome) crossSettings(app *App, from int, center float32) bool {
	if app.settingsTab.page == nil || chrome.settingsX < 0 {
		return false
	}

	mid := float32(chrome.settingsX) + float32(chrome.settingsW)/2
	slot := app.settingsSlot()

	switch {
	case from == slot-1 && center > mid:
		app.settingsTab.slot = slot - 1
		return true
	case from == slot && center < mid:
		app.settingsTab.slot = slot + 1
		return true
	}

	return false
}

func (app *App) hideSettings() {
	if !app.showingSettings() {
		return
	}

	app.settingsTab.shown = false
	app.settingsTab.page.Flush()
}

func (app *App) closeCurrent() {
	if app.showingSettings() {
		app.closeSettings()
		return
	}

	app.ws.closeActivePane(app)
}

func (app *App) closeSettings() {
	app.settingsTab.page.Flush()
	app.settingsTab.lit = app.settingsTab.shown
	app.settingsTab.shown, app.settingsTab.closing = false, true
	app.ws.focusActive()
}

func (app *App) showingSettings() bool {
	return app.settingsTab.page != nil && app.settingsTab.shown
}

func (app *App) showingTerminal() bool {
	return !app.showingSettings() && app.ws.current() != nil
}

func (app *App) activeTerminalTab() int {
	if app.showingSettings() {
		return -1
	}

	return app.ws.active
}

func (chrome *chrome) settingsTabChip(app *App, gtx Context, x, width int) int {
	tab := &app.settingsTab

	if tab.page == nil {
		return 0
	}

	if tab.closing {
		gtx = gtx.Disabled()
	}

	if tab.close.Clicked(gtx) {
		app.closeSettings()
		gtx.Execute(op.InvalidateCmd{})
	}

	if tab.row.Clicked(gtx) {
		app.revealSettings()
	}

	ui := app.kit
	th := app.th()
	height := gtx.Dp(tabHeight)
	top := gtx.Constraints.Max.Y - height

	if width < gtx.Dp(settingsChipMin) {
		gtx.Execute(op.InvalidateCmd{})
		return width
	}

	defer op.Offset(image.Pt(x, top)).Push(gtx.Ops).Pop()
	size := image.Pt(width, height)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	tab.track.placedX = x
	defer func() {
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, &tab.track)
		pass.Pop()
	}()
	hover := ui.Hover(gtx, kit.Key(&tab.row, 9), tab.row.Hovered())

	if !tab.shown && hover > 0 {
		kit.RRect(gtx, image.Rect(gtx.Dp(3), gtx.Dp(4), width-gtx.Dp(3), height-gtx.Dp(4)), gtx.Dp(th.RadiusSmall), kit.Fade(th.Hover, hover*2))
	}

	foreground := kit.Lerp(kit.Lerp(th.TextMuted, th.Text, hover), th.Text, kit.B2F(tab.shown || tab.closing && tab.lit))

	if tab.closing {
		left := float32(width) / float32(gtx.Dp(tabMaxWidth))
		foreground = kit.Fade(foreground, left*left)
	}

	tab.row.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 12, Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return icons.Settings.Layout(gtx, 16, foreground) }),
				layout.Rigid(kit.Gap(8)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = height
					return layout.W.Layout(gtx, func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Color: foreground, MaxLines: 1}, settingsTabTitle)
					})
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					if !(tab.shown || tab.row.Hovered() || tab.close.Hovered()) {
						return Dimensions{Size: image.Pt(gtx.Dp(22), gtx.Dp(22))}
					}

					return ui.IconButtonSized(gtx, &tab.close, icons.Close, false, 22, 13, th.TextMuted)
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})

	return width
}
