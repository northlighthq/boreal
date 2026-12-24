package terminal

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/windgatesh/vt/input"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

const (
	barHeight  = unit.Dp(50)
	barCompact = unit.Dp(40)
	chipInset  = unit.Dp(6)
	chipH      = unit.Dp(36)
	chipGap    = unit.Dp(5)
	barPadX    = unit.Dp(8)
	arrowSize  = unit.Dp(17)
	pageKeys   = 8
	pageCount  = 4
	moreLabel  = "···"
	shortLabel = 3
)

type barKey struct {
	name  string
	label string
	icon  *icons.Icon
	key   input.Key
	text  string
	latch int
}

const (
	latchNone = iota
	latchCtrl
	latchAlt
)

var barPages = [pageCount][pageKeys]barKey{
	{
		{label: "Esc", key: input.KeyEscape},
		{label: "Tab", key: input.KeyTab},
		{label: "Ctrl", latch: latchCtrl},
		{label: "Alt", latch: latchAlt},
		{name: "Left", icon: icons.ArrowLeft, key: input.KeyLeft},
		{name: "Up", icon: icons.ArrowUp, key: input.KeyUp},
		{name: "Down", icon: icons.ArrowDown, key: input.KeyDown},
		{name: "Right", icon: icons.ArrowRight, key: input.KeyRight},
	},
	{
		{label: "|", text: "|"},
		{label: "/", text: "/"},
		{label: "-", text: "-"},
		{label: "~", text: "~"},
		{label: "Home", key: input.KeyHome},
		{label: "End", key: input.KeyEnd},
		{label: "PgUp", key: input.KeyPageUp},
		{label: "PgDn", key: input.KeyPageDown},
	},
	{
		{label: "F1", key: input.KeyF1},
		{label: "F2", key: input.KeyF2},
		{label: "F3", key: input.KeyF3},
		{label: "F4", key: input.KeyF4},
		{label: "F5", key: input.KeyF5},
		{label: "F6", key: input.KeyF6},
		{label: "F7", key: input.KeyF7},
		{label: "F8", key: input.KeyF8},
	},
	{
		{label: "F9", key: input.KeyF9},
		{label: "F10", key: input.KeyF10},
		{label: "F11", key: input.KeyF11},
		{label: "F12", key: input.KeyF12},
		{label: "Ins", key: input.KeyInsert},
		{label: "Del", key: input.KeyDelete},
		{label: "^C", text: "\x03"},
		{label: "^D", text: "\x04"},
	},
}

type keyBar struct {
	clks [pageCount][pageKeys]widget.Clickable
	more widget.Clickable
	menu widget.Clickable
	page int
}

func (bar *keyBar) Layout(gtx Context, toolkit *kit.Kit, entry *Session, compact bool) Dimensions {
	th := toolkit.Th

	for position := range bar.clks {
		for index := range bar.clks[position] {
			if bar.clks[position][index].Clicked(gtx) {
				bar.press(entry, barPages[position][index])
			}
		}
	}

	if bar.more.Clicked(gtx) {
		bar.page = (bar.page + 1) % pageCount
	}

	height := barHeight

	if compact {
		height = barCompact
	}

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
	kit.Rect(gtx, image.Rectangle{Max: size}, th.Panel)
	kit.Rect(gtx, image.Rect(0, 0, size.X, max(gtx.Dp(1)/2, 1)), th.Divider)
	gtx.Constraints = layout.Exact(size)

	children := make([]layout.FlexChild, 0, 2*pageKeys+3)

	for index := range pageKeys {
		bk := barPages[bar.page][index]
		on := (bk.latch == latchCtrl && entry.ctrl) || (bk.latch == latchAlt && entry.alt)
		children = append(children,
			layout.Flexed(1, func(gtx Context) Dimensions { return bar.chip(gtx, toolkit, &bar.clks[bar.page][index], bk, on) }),
			layout.Rigid(ui.Gap(chipGap)),
		)
	}

	children = append(children, layout.Flexed(1, func(gtx Context) Dimensions {
		return bar.chip(gtx, toolkit, &bar.more, barKey{name: "More keys", label: moreLabel}, bar.page > 0)
	}))

	if compact {
		children = append(children,
			layout.Rigid(ui.Gap(chipGap)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				return bar.chip(gtx, toolkit, &bar.menu, barKey{name: "Session menu", icon: icons.LucideMore}, false)
			}),
		)
	}

	layout.Inset{Left: barPadX, Right: barPadX}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})

	return Dimensions{Size: size}
}

func (bar *keyBar) chip(gtx Context, toolkit *kit.Kit, clk *widget.Clickable, bk barKey, on bool) Dimensions {
	th := toolkit.Th

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		ui.Named(gtx, bk.name)
		semantic.SelectedOp(on).Add(gtx.Ops)
		bg, fg := th.Selection, th.Text

		switch {
		case on:
			bg, fg = th.Accent, th.OnAccent
		case clk.Pressed():
			bg = kit.Lerp(th.Selection, th.Text, 0.14)
		}

		size := image.Pt(gtx.Constraints.Max.X, min(gtx.Dp(chipH), gtx.Constraints.Max.Y-gtx.Dp(chipInset)))
		kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.RadiusSmall), bg)
		gtx.Constraints = layout.Exact(size)

		return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
			if bk.icon != nil {
				return bk.icon.Layout(gtx, arrowSize, fg)
			}

			ts := ui.TextSub

			if len(bk.label) > shortLabel {
				ts = ui.TextCaption - 1
			}

			return toolkit.Label(gtx, kit.TextStyle{Size: ts, Color: fg, Mono: true, MaxLines: 1}, bk.label)
		})
	})
}

func (bar *keyBar) press(entry *Session, bk barKey) {
	switch bk.latch {
	case latchCtrl:
		entry.ctrl = !entry.ctrl
		return
	case latchAlt:
		entry.alt = !entry.alt
		return
	}

	if bk.text != "" {
		entry.View.SendText(entry.transform(bk.text))
		return
	}

	entry.View.SendKey(bk.key, entry.mods())
}
