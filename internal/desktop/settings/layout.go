package settings

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/kit"
)

const (
	rowPadX      = unit.Dp(16)
	rowPadY      = unit.Dp(12)
	rowMinHeight = unit.Dp(52)
	controlGap   = unit.Dp(24)
	groupGap     = unit.Dp(22)
	stackBelow   = unit.Dp(440)
	selectWidth  = unit.Dp(220)
	fieldWidth   = unit.Dp(100)
	wideField    = unit.Dp(260)
	dividerAlpha = 0.7
	cardLift     = 0.04
)

type page struct {
	ui *kit.Kit
}

func (page page) header(title string) layout.FlexChild {
	return layout.Rigid(func(gtx Context) Dimensions {
		return layout.Inset{Bottom: 22}.Layout(gtx, func(gtx Context) Dimensions {
			return page.ui.Label(gtx, kit.TextStyle{Size: page.ui.Th.TextSizeLarge, Weight: font.SemiBold}, title)
		})
	})
}

func (page page) group(title string, rows ...layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx Context) Dimensions {
		return layout.Inset{Bottom: groupGap}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					if title == "" {
						return Dimensions{}
					}

					return layout.Inset{Left: 2, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
						return page.ui.Label(gtx, kit.TextStyle{Size: page.ui.Th.TextSizeSmall, Color: page.ui.Th.TextMuted, Weight: font.Medium}, title)
					})
				}),
				layout.Rigid(func(gtx Context) Dimensions { return page.card(gtx, rows) }),
			)
		})
	})
}

func (page page) card(gtx Context, rows []layout.Widget) Dimensions {
	th := page.ui.Th
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	items := make([]layout.FlexChild, 0, 2*len(rows))

	for index, content := range rows {
		if index > 0 {
			items = append(items, layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Left: rowPadX}.Layout(gtx, func(gtx Context) Dimensions {
					size := image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(1)/2, 1))
					kit.Rect(gtx, image.Rectangle{Max: size}, kit.Fade(th.FieldLine, dividerAlpha))
					return Dimensions{Size: size}
				})
			}))
		}

		items = append(items, layout.Rigid(content))
	}

	rec := op.Record(gtx.Ops)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
	call := rec.Stop()
	area := image.Rectangle{Max: dims.Size}
	radius := gtx.Dp(th.Radius)
	if th.Chrome.OutlinedCards {
		kit.RRect(gtx, area, radius, kit.Lerp(th.Editor, th.Text, cardLift))
		call.Add(gtx.Ops)
		kit.Border(gtx, area, radius, 1, th.Border)
		return dims
	}

	kit.RRect(gtx, area, radius, th.Panel)
	defer clip.UniformRRect(area, radius).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return dims
}

func (page page) item(title, desc string, control layout.Widget) layout.Widget {
	return page.itemColor(title, desc, page.ui.Th.TextMuted, control)
}

func (page page) itemColor(title, desc string, descColor color.NRGBA, control layout.Widget) layout.Widget {
	ui := page.ui
	th := ui.Th

	text := func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{MaxLines: 2}, title) }),
			layout.Rigid(func(gtx Context) Dimensions {
				if desc == "" {
					return Dimensions{}
				}

				return layout.Inset{Top: 3}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: descColor, MaxLines: 4}, desc)
				})
			}),
		)
	}

	return func(gtx Context) Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		stacked := gtx.Constraints.Max.X < gtx.Dp(stackBelow)

		return layout.Inset{Left: rowPadX, Right: rowPadX, Top: rowPadY, Bottom: rowPadY}.Layout(gtx, func(gtx Context) Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(rowMinHeight - 2*rowPadY)

			if control == nil {
				return layout.W.Layout(gtx, text)
			}

			if stacked {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(text),
					layout.Rigid(kit.Gap(10)),
					layout.Rigid(control),
				)
			}

			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, text),
				layout.Rigid(kit.Gap(controlGap)),
				layout.Rigid(control),
			)
		})
	}
}

func (page page) block(content layout.Widget) layout.Widget {
	return func(gtx Context) Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: rowPadX, Right: rowPadX, Top: rowPadY, Bottom: rowPadY}.Layout(gtx, content)
	}
}

func (page page) note(text string, tint color.NRGBA) layout.Widget {
	return page.block(func(gtx Context) Dimensions {
		return page.ui.Label(gtx, kit.TextStyle{Size: page.ui.Th.TextSizeSmall, Color: tint, MaxLines: 6}, text)
	})
}

func (page page) toggle(toggle *widget.Bool) layout.Widget {
	return func(gtx Context) Dimensions { return page.ui.Toggle(gtx, toggle) }
}

func (page page) width(width unit.Dp, inner layout.Widget) layout.Widget {
	return func(gtx Context) Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(width))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return inner(gtx)
	}
}

func (page page) field(ed *widget.Editor, hint string, width unit.Dp) layout.Widget {
	return page.width(width, func(gtx Context) Dimensions { return page.ui.Field(gtx, ed, kit.FieldOpts{Hint: hint}) })
}

func (page page) choose(choices *kit.Select, options []string) layout.Widget {
	return page.width(selectWidth, func(gtx Context) Dimensions { return page.ui.Select(gtx, choices, options) })
}

func (page page) segmented(segmented *kit.Segmented, options []string) layout.Widget {
	return func(gtx Context) Dimensions { return page.ui.Segmented(gtx, segmented, options) }
}
