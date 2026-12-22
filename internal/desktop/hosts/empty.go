package hosts

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	welcomeMargin    = unit.Dp(10)
	welcomePadding   = unit.Dp(18)
	welcomeDash      = unit.Dp(6)
	welcomeDashGap   = unit.Dp(4)
	welcomeSketchW   = unit.Dp(120)
	welcomeSketchRow = unit.Dp(18)
	welcomeSketchGap = unit.Dp(6)
	welcomeDot       = unit.Dp(6)
	welcomeLinkGap   = unit.Dp(14)
)

func (p *Panel) gettingStarted(a base.Host, gtx C) D {
	k := a.Kit()
	th := k.Th

	return layout.UniformInset(welcomeMargin).Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		macro := op.Record(gtx.Ops)
		dims := layout.UniformInset(welcomePadding).Layout(gtx, func(gtx C) D {
			full := gtx.Constraints.Max.X
			gtx.Constraints.Min.X = 0

			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return hostSketch(k, gtx) }),
				layout.Rigid(kit.Gap(16)),
				layout.Rigid(func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Weight: font.SemiBold}, "Add your first host")
				}),
				layout.Rigid(kit.Gap(4)),
				layout.Rigid(func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3, Align: text.Middle}, "Create one, or bring in the hosts you already use.")
				}),
				layout.Rigid(kit.Gap(16)),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = full
					return k.Button(gtx, &p.emptyAdd, kit.Primary, icons.Add, "New host")
				}),
				layout.Rigid(kit.Gap(12)),
				layout.Rigid(func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return welcomeLink(k, gtx, &p.emptyImport, "Import ssh config") }),
						layout.Rigid(kit.Gap(welcomeLinkGap)),
						layout.Rigid(func(gtx C) D { return welcomeLink(k, gtx, &p.emptyBackup, "Restore backup") }),
					)
				}),
			)
		})
		call := macro.Stop()
		dims.Size.X = gtx.Constraints.Max.X
		box := image.Rectangle{Max: dims.Size}
		radius := gtx.Dp(th.RadiusLarge)
		kit.RRect(gtx, box, radius, kit.Fade(th.Field, 0.5))
		dashedBorder(gtx, box, radius, th.FieldLine)
		call.Add(gtx.Ops)
		return dims
	})
}

func welcomeLink(k *kit.Kit, gtx C, click *widget.Clickable, label string) D {
	th := k.Th

	return click.Layout(gtx, func(gtx C) D {
		hover := k.Hover(gtx, kit.Key(click, 0), click.Hovered())
		dims := k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: kit.Lerp(th.TextMuted, th.Text, hover), Weight: font.Medium}, label)
		kit.Cursor(gtx, dims.Size, pointer.CursorPointer)
		return dims
	})
}

func hostSketch(k *kit.Kit, gtx C) D {
	th := k.Th
	width, row, gap := gtx.Dp(welcomeSketchW), gtx.Dp(welcomeSketchRow), gtx.Dp(welcomeSketchGap)
	dot := gtx.Dp(welcomeDot)
	shares := []int{70, 52, 62}
	fades := []float32{1, 0.6, 0.3}

	for i, share := range shares {
		top := i * (row + gap)
		line := image.Rect(0, top, width, top+row)
		kit.RRect(gtx, line, gtx.Dp(th.RadiusSmall), kit.Fade(th.Field, fades[i]))
		kit.Border(gtx, line, gtx.Dp(th.RadiusSmall), 1, kit.Fade(th.FieldLine, fades[i]))

		center := top + row/2
		dotColor := kit.Fade(th.Success, fades[i])
		kit.RRect(gtx, image.Rect(row/2-dot/2, center-dot/2, row/2+dot/2, center+dot/2), dot/2, dotColor)

		barLeft := row
		barRight := barLeft + (width-row-dot)*share/100
		kit.RRect(gtx, image.Rect(barLeft, center-2, barRight, center+2), 2, kit.Fade(th.TextFaint, fades[i]))
	}

	return D{Size: image.Pt(width, len(shares)*(row+gap)-gap)}
}

func dashedBorder(gtx C, box image.Rectangle, radius int, tint color.NRGBA) {
	dash, gap := gtx.Dp(welcomeDash), gtx.Dp(welcomeDashGap)

	for x := box.Min.X + radius; x < box.Max.X-radius; x += dash + gap {
		end := min(x+dash, box.Max.X-radius)
		kit.Rect(gtx, image.Rect(x, box.Min.Y, end, box.Min.Y+1), tint)
		kit.Rect(gtx, image.Rect(x, box.Max.Y-1, end, box.Max.Y), tint)
	}

	for y := box.Min.Y + radius; y < box.Max.Y-radius; y += dash + gap {
		end := min(y+dash, box.Max.Y-radius)
		kit.Rect(gtx, image.Rect(box.Min.X, y, box.Min.X+1, end), tint)
		kit.Rect(gtx, image.Rect(box.Max.X-1, y, box.Max.X, end), tint)
	}

	corners := []image.Rectangle{
		image.Rect(box.Min.X, box.Min.Y, box.Min.X+radius, box.Min.Y+radius),
		image.Rect(box.Max.X-radius, box.Min.Y, box.Max.X, box.Min.Y+radius),
		image.Rect(box.Min.X, box.Max.Y-radius, box.Min.X+radius, box.Max.Y),
		image.Rect(box.Max.X-radius, box.Max.Y-radius, box.Max.X, box.Max.Y),
	}

	for _, corner := range corners {
		area := clip.Rect(corner).Push(gtx.Ops)
		kit.Border(gtx, box, radius, 1, tint)
		area.Pop()
	}
}
