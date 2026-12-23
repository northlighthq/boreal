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

func (a *App) OpenSettings() {
	a.palette.Close()

	if a.settingsTab.page == nil {
		a.settingsTab.page = settings.New(a)
		a.settingsTab.grow.Set(0)
		a.settingsTab.appear.Set(0)
		a.settingsTab.slot, a.settingsTab.placed = len(a.ws.tabs), true
	}

	a.revealSettings()
}

func (a *App) revealSettings() {
	a.settingsTab.shown, a.settingsTab.closing = true, false
}

func (a *App) settingsPage(gtx C) D {
	kit.Fill(gtx, a.th().Editor)
	return a.paintSettings(gtx, a.settingsTab.appear.Animate(gtx, 1, kit.Slow))
}

func (a *App) settingsExit(gtx C) float32 {
	if a.settingsTab.page == nil {
		return 0
	}

	return a.settingsTab.appear.Leave(gtx, 0, kit.Slow)
}

func (a *App) paintSettings(gtx C, shown float32) D {
	rise := int(float32(gtx.Dp(settingsRise)) * (1 - shown))
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	defer op.Offset(image.Pt(0, rise)).Push(gtx.Ops).Pop()
	return a.settingsTab.page.Page(gtx)
}

func (a *App) settingsChipWidth(gtx C, full int) int {
	if a.settingsTab.page == nil {
		return 0
	}

	if !a.settingsTab.closing {
		return int(float32(full) * a.settingsTab.grow.Animate(gtx, 1, kit.Slow))
	}

	width := int(float32(full) * a.settingsTab.grow.Leave(gtx, 0, kit.Slow))

	if width <= 0 {
		a.settingsTab = settingsTab{}
	}

	return width
}

func (a *App) settingsSlot() int {
	if !a.settingsTab.placed {
		return len(a.ws.tabs)
	}

	return min(max(a.settingsTab.slot, 0), len(a.ws.tabs))
}

func (c *chrome) settingsEvents(a *App, gtx C, width int) {
	tr := &a.settingsTab.track

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tr, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})

		if !ok {
			break
		}

		e, isPointer := ev.(pointer.Event)

		if !isPointer {
			continue
		}

		switch e.Kind {
		case pointer.Press:
			if e.Buttons.Contain(pointer.ButtonPrimary) {
				tr.press(e)
			}
		case pointer.Drag:
			if tr.down && tr.follow(gtx, e) {
				a.settingsTab.slot = c.slotAt(a, tr.center(width))
				gtx.Execute(op.InvalidateCmd{})
			}
		case pointer.Release, pointer.Cancel:
			tr.down, tr.dragging = false, false
		}
	}
}

func (c *chrome) slotAt(a *App, center float32) int {
	slot := 0

	for i, t := range a.ws.tabs {
		p, ok := c.tabPos[t]

		if ok && float32(p[0]+p[1]/2) < center {
			slot = i + 1
		}
	}

	return slot
}

func (c *chrome) crossSettings(a *App, from int, center float32) bool {
	if a.settingsTab.page == nil || c.settingsX < 0 {
		return false
	}

	mid := float32(c.settingsX) + float32(c.settingsW)/2
	slot := a.settingsSlot()

	switch {
	case from == slot-1 && center > mid:
		a.settingsTab.slot = slot - 1
		return true
	case from == slot && center < mid:
		a.settingsTab.slot = slot + 1
		return true
	}

	return false
}

func (a *App) hideSettings() {
	if !a.showingSettings() {
		return
	}

	a.settingsTab.shown = false
	a.settingsTab.page.Flush()
}

func (a *App) closeCurrent() {
	if a.showingSettings() {
		a.closeSettings()
		return
	}

	a.ws.closeActivePane(a)
}

func (a *App) closeSettings() {
	a.settingsTab.page.Flush()
	a.settingsTab.lit = a.settingsTab.shown
	a.settingsTab.shown, a.settingsTab.closing = false, true
	a.ws.focusActive()
}

func (a *App) showingSettings() bool {
	return a.settingsTab.page != nil && a.settingsTab.shown
}

func (a *App) showingTerminal() bool {
	return !a.showingSettings() && a.ws.current() != nil
}

func (a *App) activeTerminalTab() int {
	if a.showingSettings() {
		return -1
	}

	return a.ws.active
}

func (c *chrome) settingsTabChip(a *App, gtx C, x, w int) int {
	tab := &a.settingsTab

	if tab.page == nil {
		return 0
	}

	if tab.closing {
		gtx = gtx.Disabled()
	}

	if tab.close.Clicked(gtx) {
		a.closeSettings()
		gtx.Execute(op.InvalidateCmd{})
	}

	if tab.row.Clicked(gtx) {
		a.revealSettings()
	}

	k := a.kit
	th := a.th()
	height := gtx.Dp(tabHeight)
	top := gtx.Constraints.Max.Y - height

	if w < gtx.Dp(settingsChipMin) {
		gtx.Execute(op.InvalidateCmd{})
		return w
	}

	defer op.Offset(image.Pt(x, top)).Push(gtx.Ops).Pop()
	size := image.Pt(w, height)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	tab.track.placedX = x
	defer func() {
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, &tab.track)
		pass.Pop()
	}()
	hover := k.Hover(gtx, kit.Key(&tab.row, 9), tab.row.Hovered())

	if !tab.shown && hover > 0 {
		kit.RRect(gtx, image.Rect(gtx.Dp(3), gtx.Dp(4), w-gtx.Dp(3), height-gtx.Dp(4)), gtx.Dp(th.RadiusSmall), kit.Fade(th.Hover, hover*2))
	}

	foreground := kit.Lerp(kit.Lerp(th.TextMuted, th.Text, hover), th.Text, kit.B2F(tab.shown || tab.closing && tab.lit))

	if tab.closing {
		left := float32(w) / float32(gtx.Dp(tabMaxWidth))
		foreground = kit.Fade(foreground, left*left)
	}

	tab.row.Layout(gtx, func(gtx C) D {
		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 12, Right: 6}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return icons.Settings.Layout(gtx, 16, foreground) }),
				layout.Rigid(kit.Gap(8)),
				layout.Flexed(1, func(gtx C) D {
					gtx.Constraints.Min.Y = height
					return layout.W.Layout(gtx, func(gtx C) D {
						return k.Label(gtx, kit.TextStyle{Color: foreground, MaxLines: 1}, settingsTabTitle)
					})
				}),
				layout.Rigid(func(gtx C) D {
					if !(tab.shown || tab.row.Hovered() || tab.close.Hovered()) {
						return D{Size: image.Pt(gtx.Dp(22), gtx.Dp(22))}
					}

					return k.IconButtonSized(gtx, &tab.close, icons.Close, false, 22, 13, th.TextMuted)
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return D{Size: size}
	})

	return w
}
