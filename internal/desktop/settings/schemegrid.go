package settings

import (
	"image"
	"image/color"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
)

const (
	thumbWidth     = unit.Dp(132)
	thumbHeight    = unit.Dp(64)
	thumbGap       = unit.Dp(10)
	thumbLabelGap  = unit.Dp(6)
	thumbBarHeight = unit.Dp(5)
	thumbInset     = unit.Dp(10)
	thumbLineGap   = unit.Dp(7)
	thumbBorder    = unit.Dp(2)
	thumbLift      = unit.Dp(3)
	thumbOutline   = unit.Dp(1)
	thumbTopRoom   = unit.Dp(8)

	thumbOutlineAlpha = 0.45
)

var thumbLines = [][]struct {
	slot  int
	share int
}{
	{{ansiGreen, 34}, {ansiBlue, 22}, {-1, 20}},
	{{-1, 26}, {ansiMagenta, 18}},
	{{ansiRed, 30}, {-1, 36}},
	{{ansiYellow, 22}, {-1, 28}},
}

func (dialog *Dialog) schemeColors(index int, names []string) (background, foreground color.NRGBA, ansi [16]color.NRGBA) {
	if bg, fg, palette, ok := theme.SchemePreview(names[index]); ok {
		for slot, value := range palette {
			ansi[slot] = rgb(value)
		}

		return rgb(bg), rgb(fg), ansi
	}

	if dialog.schemes.themeColors == nil {
		dialog.schemes.themeColors = theme.Build(dialog.saved.Theme, theme.Options{})
	}

	colors := dialog.schemes.themeColors
	return colors.Background, colors.Foreground, colors.ANSI
}

func (dialog *Dialog) schemeGrid(page page) layout.Widget {
	return page.block(func(gtx Context) Dimensions {
		ui := page.ui
		names := theme.Schemes()

		for len(dialog.thumbs) < len(names) {
			dialog.thumbs = append(dialog.thumbs, widget.Clickable{})
		}

		for index := range names {
			if dialog.thumbs[index].Clicked(gtx) {
				dialog.scheme.Value = index
			}
		}

		cardWidth, gap := gtx.Dp(thumbWidth), gtx.Dp(thumbGap)
		columns := max((gtx.Constraints.Max.X+gap)/(cardWidth+gap), 1)
		cardWidth = (gtx.Constraints.Max.X - gap*(columns-1)) / columns
		lift := gtx.Dp(thumbLift) + gtx.Dp(thumbTopRoom)
		cardHeight := gtx.Dp(thumbHeight) + gtx.Dp(thumbLabelGap) + gtx.Sp(ui.Th.TextSizeSmall)*3/2
		rows := (len(names) + columns - 1) / columns

		for index, name := range names {
			column, row := index%columns, index/columns
			offset := op.Offset(image.Pt(column*(cardWidth+gap), lift+row*(cardHeight+gap))).Push(gtx.Ops)
			dialog.schemeThumb(ui, gtx, index, names, name, cardWidth)
			offset.Pop()
		}

		return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, lift+rows*(cardHeight+gap)-gap)}
	})
}

func (dialog *Dialog) schemeThumb(ui *kit.Kit, gtx Context, index int, names []string, name string, width int) {
	th := ui.Th
	height := gtx.Dp(thumbHeight)
	background, foreground, ansi := dialog.schemeColors(index, names)
	selected := index == dialog.scheme.Value
	click := &dialog.thumbs[index]

	gtx.Constraints = layout.Exact(image.Pt(width, height+gtx.Dp(thumbLabelGap)+gtx.Sp(th.TextSizeSmall)*3/2))
	click.Layout(gtx, func(gtx Context) Dimensions {
		hover := ui.Hover(gtx, kit.Key(click, 0), click.Hovered())
		chosen := ui.Animated(gtx, kit.Key(click, 1), kit.B2F(selected), kit.Normal)
		lift := op.Offset(image.Pt(0, -int(float32(gtx.Dp(thumbLift))*max(hover, chosen)))).Push(gtx.Ops)
		radius := gtx.Dp(th.Radius)
		box := image.Rect(0, 0, width, height)
		kit.RRect(gtx, box, radius, background)

		inset, bar := gtx.Dp(thumbInset), gtx.Dp(thumbBarHeight)
		usable := width - 2*inset
		top := inset

		for _, line := range thumbLines {
			left := inset

			for _, piece := range line {
				tint := foreground

				if piece.slot >= 0 {
					tint = ansi[piece.slot]
				}

				right := left + usable*piece.share/100
				kit.RRect(gtx, image.Rect(left, top, right, top+bar), bar/2, tint)
				left = right + bar
			}

			top += bar + gtx.Dp(thumbLineGap) - bar/2
		}

		kit.Border(gtx, box, radius, float32(gtx.Dp(thumbOutline)), kit.Fade(th.TextFaint, thumbOutlineAlpha+(1-thumbOutlineAlpha)*hover))

		if chosen > 0 {
			kit.Border(gtx, box, radius, float32(gtx.Dp(thumbBorder)), kit.Fade(th.Accent, chosen))
		}

		lift.Pop()

		label := th.TextMuted

		if selected {
			label = th.Text
		}

		offset := op.Offset(image.Pt(0, height+gtx.Dp(thumbLabelGap))).Push(gtx.Ops)
		ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: label, MaxLines: 1}, name)
		offset.Pop()

		kit.Cursor(gtx, gtx.Constraints.Max, pointer.CursorPointer)
		return Dimensions{Size: gtx.Constraints.Max}
	})
}
