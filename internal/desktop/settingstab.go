package desktop

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/desktop/settings"
)

const settingsTabTitle = "Settings"

type settingsTab struct {
	page  *settings.Dialog
	shown bool
	row   widget.Clickable
	close widget.Clickable
}

func (a *App) OpenSettings() {
	a.palette.Close()

	if a.settingsTab.page == nil {
		a.settingsTab.page = settings.New(a)
	}

	a.settingsTab.shown = true
}

func (a *App) closeSettings() {
	a.settingsTab = settingsTab{}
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

	if tab.close.Clicked(gtx) {
		a.closeSettings()
		return 0
	}

	if tab.row.Clicked(gtx) {
		tab.shown = true
	}

	k := a.kit
	th := a.th()
	height := gtx.Dp(tabHeight)
	top := gtx.Constraints.Max.Y - height

	if tab.shown {
		offset := op.Offset(image.Pt(x, top)).Push(gtx.Ops)
		c.activeTab(a, gtx, x, w, height)
		offset.Pop()
	}

	defer op.Offset(image.Pt(x, top)).Push(gtx.Ops).Pop()
	size := image.Pt(w, height)
	hover := k.Hover(gtx, kit.Key(&tab.row, 9), tab.row.Hovered())

	if !tab.shown && hover > 0 {
		kit.RRect(gtx, image.Rect(gtx.Dp(3), gtx.Dp(4), w-gtx.Dp(3), height-gtx.Dp(4)), gtx.Dp(th.RadiusSmall), kit.Fade(th.Hover, hover*2))
	}

	foreground := kit.Lerp(kit.Lerp(th.TextMuted, th.Text, hover), th.Text, kit.B2F(tab.shown))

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
