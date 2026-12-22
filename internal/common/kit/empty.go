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

	emptyColumn     = unit.Dp(232)
	emptyBadge      = unit.Dp(56)
	emptyHalo       = unit.Dp(10)
	emptyBadgeIcon  = 24
	emptyHaloAlpha  = 0.35
	emptyActionsGap = unit.Dp(20)
)

func (k *Kit) EmptyState(gtx C, ic *icons.Icon, title, hint string, actions ...layout.Widget) D {
	th := k.Th

	if th.CenteredEmpty {
		return k.centeredEmpty(gtx, ic, title, hint, actions)
	}

	inset := layout.Inset{Top: emptyTop, Left: 24, Right: 24}
	tile := unit.Dp(emptyTile)
	tileFill, iconColor := th.Hover, th.TextMuted

	return inset.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)

		return layout.N.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min = image.Point{}
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(280))

			children := []layout.FlexChild{
				layout.Rigid(func(gtx C) D {
					side := gtx.Dp(tile)
					r := image.Rectangle{Max: image.Pt(side, side)}

					if th.PlainIcons {
						gtx.Constraints = layout.Exact(r.Max)
						return layout.Center.Layout(gtx, func(gtx C) D { return ic.Layout(gtx, emptyIconLarge, iconColor) })
					}

					RRect(gtx, r, gtx.Dp(th.RadiusLarge), tileFill)
					Border(gtx, r, gtx.Dp(th.RadiusLarge), 1, th.Border)
					gtx.Constraints = layout.Exact(r.Max)
					return layout.Center.Layout(gtx, func(gtx C) D { return ic.Layout(gtx, 22, iconColor) })
				}),
				layout.Rigid(Gap(14)),
				layout.Rigid(func(gtx C) D { return k.Label(gtx, TextStyle{Weight: font.SemiBold}, title) }),
			}

			if hint != "" {
				children = append(children,
					layout.Rigid(Gap(6)),
					layout.Rigid(func(gtx C) D {
						return k.Label(gtx, TextStyle{Color: th.TextMuted, Size: th.TextSizeSmall, MaxLines: 4, Align: text.Middle}, hint)
					}),
				)
			}

			if len(actions) > 0 {
				row := make([]layout.FlexChild, 0, 2*len(actions))

				for i, act := range actions {
					if i > 0 {
						row = append(row, layout.Rigid(Gap(8)))
					}

					row = append(row, layout.Rigid(act))
				}

				children = append(children,
					layout.Rigid(Gap(18)),
					layout.Rigid(func(gtx C) D {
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

						for i, act := range actions {
							if i > 0 {
								stack = append(stack, layout.Rigid(Gap(8)))
							}

							stack = append(stack, layout.Rigid(func(gtx C) D {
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

func (k *Kit) centeredEmpty(gtx C, ic *icons.Icon, title, hint string, actions []layout.Widget) D {
	th := k.Th

	return layout.Inset{Bottom: emptyCenteredUp, Left: 20, Right: 20}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = gtx.Constraints.Max

		return layout.Center.Layout(gtx, func(gtx C) D {
			column := min(gtx.Constraints.Max.X, gtx.Dp(emptyColumn))
			gtx.Constraints = layout.Constraints{Max: image.Pt(column, gtx.Constraints.Max.Y)}

			children := []layout.FlexChild{
				layout.Rigid(func(gtx C) D { return k.emptyBadge(gtx, ic) }),
				layout.Rigid(Gap(16)),
				layout.Rigid(func(gtx C) D {
					return k.Label(gtx, TextStyle{Size: th.TextSizeLarge, Weight: font.SemiBold}, title)
				}),
			}

			if hint != "" {
				children = append(children,
					layout.Rigid(Gap(6)),
					layout.Rigid(func(gtx C) D {
						return k.Label(gtx, TextStyle{Color: th.TextMuted, Size: th.TextSizeSmall, MaxLines: 4, Align: text.Middle}, hint)
					}),
				)
			}

			for i, act := range actions {
				gap := Gap(8)

				if i == 0 {
					gap = Gap(emptyActionsGap)
				}

				children = append(children, layout.Rigid(gap), layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = column
					return act(gtx)
				}))
			}

			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (k *Kit) emptyBadge(gtx C, ic *icons.Icon) D {
	th := k.Th
	halo := gtx.Dp(emptyHalo)
	side := gtx.Dp(emptyBadge)
	full := side + 2*halo
	outer := image.Rectangle{Max: image.Pt(full, full)}
	inner := image.Rect(halo, halo, halo+side, halo+side)

	RRect(gtx, outer, full/2, Fade(th.Field, emptyHaloAlpha))
	RRect(gtx, inner, side/2, th.Field)
	Border(gtx, inner, side/2, 1, th.FieldLine)

	iconSide := gtx.Dp(unit.Dp(emptyBadgeIcon))
	offset := op.Offset(image.Pt((full-iconSide)/2, (full-iconSide)/2)).Push(gtx.Ops)
	ic.Layout(gtx, emptyBadgeIcon, th.Text)
	offset.Pop()

	return D{Size: outer.Max}
}
