package kit

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/keys"
)

const (
	keycapPadX        = unit.Dp(6)
	keycapHeight      = unit.Dp(20)
	keycapGap         = unit.Dp(4)
	shortcutSeparator = "+"
)

func (ui *Kit) Shortcut(gtx Context, shortcut string) Dimensions {
	return ui.Keycaps(gtx, strings.Split(keys.Label(shortcut), shortcutSeparator)...)
}

func (ui *Kit) Keycaps(gtx Context, labels ...string) Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(labels))

	for index, label := range labels {
		if index > 0 {
			children = append(children, layout.Rigid(Gap(keycapGap)))
		}

		children = append(children, layout.Rigid(func(gtx Context) Dimensions { return ui.keycap(gtx, label) }))
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

func (ui *Kit) keycap(gtx Context, label string) Dimensions {
	th := ui.Th
	height := gtx.Dp(keycapHeight)
	macro := op.Record(gtx.Ops)
	text := layout.Inset{Left: keycapPadX, Right: keycapPadX}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.Y = height
		return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
			return ui.Label(gtx, TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, label)
		})
	})
	call := macro.Stop()

	box := image.Rectangle{Max: image.Pt(max(text.Size.X, height), height)}
	radius := gtx.Dp(th.RadiusSmall)
	fill, line := th.Field, th.FieldLine

	if th.Chrome.Glass {
		fill, line = th.GlassRaised, color.NRGBA{}
	}

	RRect(gtx, box, radius, fill)
	Border(gtx, box, radius, 1, line)
	offset := op.Offset(image.Pt((box.Max.X-text.Size.X)/2, 0)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()

	return Dimensions{Size: box.Max}
}
