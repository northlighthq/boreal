package kit

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/northlighthq/windgate/internal/common/icons"
)

type Select struct {
	Value int
	btn   widget.Clickable
	menu  Menu
}

func (choices *Select) Update(gtx Context) bool {
	if index, ok := choices.menu.Chosen(); ok && index != choices.Value {
		choices.Value = index
		return true
	}

	return false
}

type Option struct {
	Label string
	Icon  *icons.Icon
}

func (ui *Kit) Select(gtx Context, choices *Select, options []string) Dimensions {
	opts := make([]Option, len(options))

	for index, option := range options {
		opts[index].Label = option
	}

	return ui.SelectOptions(gtx, choices, opts)
}

func (ui *Kit) SelectOptions(gtx Context, choices *Select, options []Option) Dimensions {
	th := ui.Th
	choices.Update(gtx)

	if choices.btn.Clicked(gtx) {
		items := make([]MenuItem, len(options))

		for index, option := range options {
			items[index] = MenuItem{Label: option.Label, Icon: option.Icon, Checked: index == choices.Value}
		}

		choices.menu.Open(items, image.Pt(0, gtx.Dp(th.FieldHeight)+gtx.Dp(2)))
	}

	var current Option

	if choices.Value >= 0 && choices.Value < len(options) {
		current = options[choices.Value]
	}

	dims := choices.btn.Layout(gtx, func(gtx Context) Dimensions {
		height := gtx.Dp(th.FieldHeight)
		width := gtx.Constraints.Max.X

		if gtx.Constraints.Min.X > 0 {
			width = gtx.Constraints.Min.X
		}

		size := image.Pt(width, height)
		area := image.Rectangle{Max: size}
		RRect(gtx, area, gtx.Dp(th.RadiusSmall), th.Field)

		line := th.FieldLine

		if choices.menu.IsOpen() {
			line = th.TextFaint
		}

		Border(gtx, area, gtx.Dp(th.RadiusSmall), 1, line)

		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 8, Right: 4}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					if current.Icon == nil {
						return Dimensions{}
					}

					return layout.Inset{Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
						return current.Icon.Layout(gtx, 16, th.TextMuted)
					})
				}),
				layout.Flexed(1, func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = height
					return layout.W.Layout(gtx, func(gtx Context) Dimensions {
						return ui.Label(gtx, TextStyle{}, current.Label)
					})
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					return icons.ExpandMore.Layout(gtx, 18, th.TextMuted)
				}),
			)
		})
		Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})

	choices.menu.Width = unit.Dp(float32(dims.Size.X) / gtx.Metric.PxPerDp)
	ui.Menu(gtx, &choices.menu)
	return dims
}
