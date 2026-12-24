package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const (
	FormRowHeight  = unit.Dp(52)
	FormLabelWidth = unit.Dp(104)
	FormAreaHeight = unit.Dp(120)
)

type FormOpts struct {
	Hint     string
	Mono     bool
	Invalid  bool
	Trailing Widget
}

func FormRow(gtx Context, ui *kit.Kit, label string, ed *widget.Editor, options FormOpts) Dimensions {
	th := ui.Th
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(FormRowHeight))
	ui.FieldArea(gtx, ed, size)
	gtx.Constraints = layout.Exact(size)
	fg := th.Text

	if options.Invalid {
		fg = th.Danger
	}

	return layout.Inset{Left: Gutter, Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(FormLabelWidth)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return layout.W.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: TextBody, Color: fg, MaxLines: 1}, label)
				})
			}),
			layout.Flexed(1, func(gtx Context) Dimensions {
				return centerY(gtx, func(gtx Context) Dimensions { return Editor(gtx, ui, ed, options.Hint, options.Mono) })
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if options.Trailing == nil {
					return layout.Spacer{Width: 10}.Layout(gtx)
				}

				return options.Trailing(gtx)
			}),
		)
	})
}

func FormArea(gtx Context, ui *kit.Kit, ed *widget.Editor, options FormOpts) Dimensions {
	minH := gtx.Dp(FormAreaHeight)
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, minH)

	if gtx.Constraints.Max.Y < minH {
		gtx.Constraints.Max.Y = minH
	}

	rec := op.Record(gtx.Ops)
	dims := layout.Inset{Left: Gutter, Right: Gutter, Top: 14, Bottom: 14}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return Editor(gtx, ui, ed, options.Hint, options.Mono)
	})
	call := rec.Stop()

	ui.FieldArea(gtx, ed, dims.Size)
	call.Add(gtx.Ops)
	return dims
}

func ActionRow(gtx Context, ui *kit.Kit, clk *widget.Clickable, ic *icons.Icon, label string, kind Kind) Dimensions {
	th := ui.Th
	fg := th.Accent

	switch kind {
	case Destructive:
		fg = th.Danger
	case Secondary, Quiet:
		fg = th.Text
	}

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		Named(gtx, "")
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(FormRowHeight))
		rec := op.Record(gtx.Ops)
		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: Gutter, Right: Gutter}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					if ic == nil {
						return Dimensions{}
					}

					return layout.Inset{Right: 12}.Layout(gtx, func(gtx Context) Dimensions { return Tile(gtx, ic, fg, color.NRGBA{}) })
				}),
				layout.Flexed(1, func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = size.Y
					return layout.W.Layout(gtx, func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Size: TextBody, Color: fg, MaxLines: 1}, label)
					})
				}),
			)
		})
		call := rec.Stop()

		if clk.Pressed() {
			kit.Rect(gtx, image.Rectangle{Max: size}, th.Pressed)
		}

		call.Add(gtx.Ops)
		return Dimensions{Size: size}
	})
}

func Heading(gtx Context, ui *kit.Kit, caption string) Dimensions {
	return layout.Inset{Left: 4, Right: 4, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions { return heading(gtx, ui, caption, "") })
}
