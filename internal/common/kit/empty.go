package kit

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/icons"
)

const (
	emptyTop        = 56
	emptyCenteredUp = 64
	emptyTile       = 44
	emptyIconLarge  = 30

	quietActionsGap = unit.Dp(12)
)

func (ui *Kit) EmptyState(gtx Context, ic *icons.Icon, title, hint string, actions ...layout.Widget) Dimensions {
	th := ui.Th

	if th.CenteredEmpty {
		return ui.centeredEmpty(gtx, ic, title, hint, actions)
	}

	inset := layout.Inset{Top: emptyTop, Left: 24, Right: 24}
	tile := unit.Dp(emptyTile)
	tileFill, iconColor := th.Hover, th.TextMuted

	return inset.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)

		return layout.N.Layout(gtx, func(gtx Context) Dimensions {
			gtx.Constraints.Min = image.Point{}
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(280))

			children := []layout.FlexChild{
				layout.Rigid(func(gtx Context) Dimensions {
					side := gtx.Dp(tile)
					area := image.Rectangle{Max: image.Pt(side, side)}

					if th.PlainIcons {
						gtx.Constraints = layout.Exact(area.Max)
						return layout.Center.Layout(gtx, func(gtx Context) Dimensions { return ic.Layout(gtx, emptyIconLarge, iconColor) })
					}

					RRect(gtx, area, gtx.Dp(th.RadiusLarge), tileFill)
					Border(gtx, area, gtx.Dp(th.RadiusLarge), 1, th.Border)
					gtx.Constraints = layout.Exact(area.Max)
					return layout.Center.Layout(gtx, func(gtx Context) Dimensions { return ic.Layout(gtx, 22, iconColor) })
				}),
				layout.Rigid(Gap(14)),
				layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, TextStyle{Weight: font.SemiBold}, title) }),
			}

			if hint != "" {
				children = append(children,
					layout.Rigid(Gap(6)),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, TextStyle{Color: th.TextMuted, Size: th.TextSizeSmall, MaxLines: 4, Align: text.Middle}, hint)
					}),
				)
			}

			if len(actions) > 0 {
				row := make([]layout.FlexChild, 0, 2*len(actions))

				for index, act := range actions {
					if index > 0 {
						row = append(row, layout.Rigid(Gap(8)))
					}

					row = append(row, layout.Rigid(act))
				}

				children = append(children,
					layout.Rigid(Gap(18)),
					layout.Rigid(func(gtx Context) Dimensions {
						wide := gtx
						wide.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
						rec := op.Record(gtx.Ops)
						dims := layout.Flex{Alignment: layout.Middle}.Layout(wide, row...)
						call := rec.Stop()

						if dims.Size.X <= gtx.Constraints.Max.X {
							call.Add(gtx.Ops)
							return dims
						}

						widest := 0

						for _, act := range actions {
							measure := op.Record(gtx.Ops)
							widest = max(widest, act(wide).Size.X)
							measure.Stop()
						}

						stack := make([]layout.FlexChild, 0, 2*len(actions))

						for index, act := range actions {
							if index > 0 {
								stack = append(stack, layout.Rigid(Gap(8)))
							}

							stack = append(stack, layout.Rigid(func(gtx Context) Dimensions {
								gtx.Constraints.Min.X = min(widest, gtx.Constraints.Max.X)
								return act(gtx)
							}))
						}

						return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, stack...)
					}),
				)
			}

			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (ui *Kit) centeredEmpty(gtx Context, _ *icons.Icon, title, hint string, actions []layout.Widget) Dimensions {
	th := ui.Th

	return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, Weight: font.Medium}, title)
			}),
		}

		if hint != "" {
			children = append(children,
				layout.Rigid(Gap(4)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, MaxLines: 3}, hint)
				}),
			)
		}

		for index, act := range actions {
			gap := Gap(6)

			if index == 0 {
				gap = Gap(quietActionsGap)
			}

			children = append(children, layout.Rigid(gap), layout.Rigid(func(gtx Context) Dimensions {
				gtx.Constraints.Min.X = 0
				return act(gtx)
			}))
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}
