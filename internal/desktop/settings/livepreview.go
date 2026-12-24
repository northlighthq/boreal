package settings

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	applyDelay         = 400 * time.Millisecond
	pageInsetTop       = unit.Dp(28)
	pageInsetSide      = unit.Dp(32)
	pageMaxWidth       = unit.Dp(1080)
	previewHeight      = unit.Dp(156)
	previewRail        = unit.Dp(40)
	previewSidebar     = unit.Dp(132)
	previewHeader      = unit.Dp(30)
	previewTabWidth    = unit.Dp(112)
	previewInset       = unit.Dp(10)
	previewBar         = unit.Dp(6)
	previewRowGap      = unit.Dp(12)
	previewIconSize    = unit.Dp(12)
	previewIconGap     = unit.Dp(14)
	previewBelowGap    = unit.Dp(18)
	previewTermLineGap = unit.Dp(3)
)

var (
	desktopTop    = color.NRGBA{R: 0x3c, G: 0x3c, B: 0x40, A: 0xff}
	desktopBottom = color.NRGBA{R: 0x1e, G: 0x1e, B: 0x22, A: 0xff}

	lightDesktopTop    = color.NRGBA{R: 0xf4, G: 0xf4, B: 0xf6, A: 0xff}
	lightDesktopBottom = color.NRGBA{R: 0xd6, G: 0xd8, B: 0xde, A: 0xff}
)

type livePreview struct {
	settings config.Settings
	built    *theme.Theme
}

func (dialog *Dialog) previewTheme(app base.Host) *theme.Theme {
	settings := dialog.collect(app)

	if dialog.live.built == nil || settings != dialog.live.settings {
		dialog.live.settings, dialog.live.built = settings, app.PreviewTheme(settings)
	}

	return dialog.live.built
}

func (dialog *Dialog) livePreviewView(app base.Host, gtx Context) Dimensions {
	ui := app.Kit()
	preview := dialog.previewTheme(app)
	background, foreground, ansi := preview.Background, preview.Foreground, preview.ANSI

	if editedBackground, editedForeground, edited, ok := dialog.editorColors(); ok {
		background, foreground, ansi = editedBackground, editedForeground, edited
	}

	glass := dialog.live.settings.Backdrop != config.BackdropNone && preview.Chrome.Glass
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(previewHeight))
	radius := gtx.Dp(ui.Th.RadiusLarge)
	frame := clip.UniformRRect(image.Rectangle{Max: size}, radius)

	area := frame.Push(gtx.Ops)

	if glass {
		top, bottom := desktopTop, desktopBottom

		if !preview.Dark {
			top, bottom = lightDesktopTop, lightDesktopBottom
		}

		paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Color1: top, Stop2: f32.Pt(float32(size.X), float32(size.Y)), Color2: bottom}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
	}

	kit.Rect(gtx, image.Rectangle{Max: size}, preview.Window)

	rail, sidebar, header := gtx.Dp(previewRail), gtx.Dp(previewSidebar), gtx.Dp(previewHeader)
	previewRailIcons(gtx, preview, rail)
	kit.Rect(gtx, image.Rect(rail, 0, rail+sidebar, size.Y), preview.Panel)
	previewSidebarRows(gtx, preview, image.Rect(rail, 0, rail+sidebar, size.Y))

	content := image.Rect(rail+sidebar, header, size.X, size.Y)
	tabLeft := content.Min.X + gtx.Dp(previewInset)
	tab := image.Rect(tabLeft, header-gtx.Dp(previewHeader)+gtx.Dp(previewBar), tabLeft+gtx.Dp(previewTabWidth), header+1)
	cornerRadius := gtx.Dp(preview.Radius)
	tabShape := clip.RRect{Rect: tab, NW: cornerRadius, NE: cornerRadius}
	imageBox := image.Rect(content.Min.X, tab.Min.Y, content.Max.X, content.Max.Y)
	dialog.previewImage(gtx, tabShape, imageBox)
	paint.FillShape(gtx.Ops, background, tabShape.Op(gtx.Ops))
	bar(gtx, image.Rect(tab.Min.X+gtx.Dp(previewInset), tab.Min.Y+tab.Dy()/2-gtx.Dp(2), tab.Max.X-gtx.Dp(previewInset*3), tab.Min.Y+tab.Dy()/2+gtx.Dp(2)), preview.Text)

	sheetRadius := gtx.Dp(preview.RadiusLarge)
	sheet := clip.RRect{Rect: image.Rectangle{Min: content.Min, Max: content.Max.Add(image.Pt(sheetRadius, sheetRadius))}, NW: sheetRadius}

	dialog.previewImage(gtx, sheet, imageBox)

	paint.FillShape(gtx.Ops, background, sheet.Op(gtx.Ops))
	previewTerminal(ui, gtx, content, foreground, ansi)

	area.Pop()
	kit.Border(gtx, image.Rectangle{Max: size}, radius, 1, ui.Th.Border)

	return Dimensions{Size: image.Pt(size.X, size.Y+gtx.Dp(previewBelowGap))}
}

func (dialog *Dialog) previewImage(gtx Context, shape clip.RRect, box image.Rectangle) {
	if dialog.live.settings.TermImage == "" || !dialog.image.thumb.ready {
		return
	}

	defer shape.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, float32(dialog.live.settings.TermImageOpacity)/100).Pop()
	dialog.image.thumb.paintCover(gtx, box)
}

func previewRailIcons(gtx Context, preview *theme.Theme, rail int) {
	icon, gap := gtx.Dp(previewIconSize), gtx.Dp(previewIconGap)
	left := (rail - icon) / 2
	top := gtx.Dp(previewInset)

	for index := 0; index < 5; index++ {
		tint := preview.TextFaint

		if index == 1 {
			tint = preview.Text
		}

		kit.RRect(gtx, image.Rect(left, top, left+icon, top+icon), icon/4, tint)
		top += icon + gap
	}
}

func previewSidebarRows(gtx Context, preview *theme.Theme, box image.Rectangle) {
	inset := gtx.Dp(previewInset)
	field := image.Rect(box.Min.X+inset, box.Min.Y+inset, box.Max.X-inset, box.Min.Y+inset+gtx.Dp(previewHeader)-gtx.Dp(previewBar))
	kit.RRect(gtx, field, gtx.Dp(preview.RadiusSmall), preview.Field)
	bar(gtx, image.Rect(field.Min.X+inset, field.Min.Y+field.Dy()/2-gtx.Dp(2), field.Min.X+field.Dx()/2, field.Min.Y+field.Dy()/2+gtx.Dp(2)), preview.TextFaint)

	top := field.Max.Y + gtx.Dp(previewRowGap)
	widths := []int{70, 52, 64, 44}

	for index, share := range widths {
		row := image.Rect(box.Min.X+inset/2, top-gtx.Dp(previewBar), box.Max.X-inset/2, top+gtx.Dp(previewBar)+gtx.Dp(2))

		if index == 0 {
			kit.RRect(gtx, row, gtx.Dp(preview.RadiusSmall), preview.Selection)
		}

		tint := preview.TextMuted

		if index == 0 {
			tint = preview.Text
		}

		bar(gtx, image.Rect(box.Min.X+inset, top, box.Min.X+inset+box.Dx()*share/100, top+gtx.Dp(2)+2), tint)
		top += gtx.Dp(previewRowGap) + gtx.Dp(previewBar)
	}
}

func previewTerminal(ui *kit.Kit, gtx Context, box image.Rectangle, foreground color.NRGBA, ansi [16]color.NRGBA) {
	lines := [][]previewSpan{
		{{"deploy@web-01", ansi[ansiGreen]}, {":", foreground}, {"~/app", ansi[ansiBlue]}, {"$ git status", foreground}},
		{{"On branch ", foreground}, {"main", ansi[ansiMagenta]}},
		{{"modified:   ", ansi[ansiRed]}, {"config.yaml", foreground}},
		{{"warning: ", ansi[ansiYellow]}, {"2 files changed", foreground}},
	}

	inset := gtx.Dp(previewInset)
	offset := op.Offset(box.Min.Add(image.Pt(inset+gtx.Dp(previewBar), inset))).Push(gtx.Ops)
	defer offset.Pop()

	children := make([]layout.FlexChild, 0, len(lines))

	for _, line := range lines {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: previewTermLineGap}.Layout(gtx, func(gtx Context) Dimensions { return previewLine(ui, gtx, line) })
		}))
	}

	area := gtx
	area.Constraints = layout.Constraints{Max: box.Size()}
	layout.Flex{Axis: layout.Vertical}.Layout(area, children...)
}

func bar(gtx Context, box image.Rectangle, tint color.NRGBA) {
	kit.RRect(gtx, box, box.Dy()/2, tint)
}
