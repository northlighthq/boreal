package settings

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/fonts"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/mobile/ui"
)

const (
	previewPad    = unit.Dp(16)
	cursorWidth   = 0.6
	cursorHeight  = 1.25
	cursorThin    = unit.Dp(2)
	ansiGreen     = 10
	ansiBlue      = 12
	previewUser   = "you@windgate"
	previewListed = "app  logs  www"
)

func termPreview(gtx Context, toolkit *kit.Kit, settings config.Settings) Dimensions {
	th := toolkit.Th
	size := unit.Sp(settings.FontSize)
	style := func(index int) kit.TextStyle {
		tint := th.Foreground

		if index >= 0 {
			tint = th.ANSI[index]
		}

		return kit.TextStyle{Size: size, Color: tint, Mono: true, Face: font.Typeface(fonts.TerminalFamily(settings.TerminalFont)), MaxLines: 1}
	}

	prompt := func(rest ...layout.FlexChild) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			parts := []layout.FlexChild{
				layout.Rigid(func(gtx Context) Dimensions { return toolkit.Label(gtx, style(ansiGreen), previewUser) }),
				layout.Rigid(func(gtx Context) Dimensions { return toolkit.Label(gtx, style(-1), ":") }),
				layout.Rigid(func(gtx Context) Dimensions { return toolkit.Label(gtx, style(ansiBlue), "~") }),
				layout.Rigid(func(gtx Context) Dimensions { return toolkit.Label(gtx, style(-1), "$ ") }),
			}

			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(parts, rest...)...)
		})
	}

	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return terminalCard(gtx, toolkit, func(gtx Context) Dimensions {
		return layout.UniformInset(previewPad).Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				prompt(layout.Rigid(func(gtx Context) Dimensions { return toolkit.Label(gtx, style(-1), "ls") })),
				layout.Rigid(func(gtx Context) Dimensions { return toolkit.Label(gtx, style(ansiBlue), previewListed) }),
				prompt(layout.Rigid(func(gtx Context) Dimensions { return cursor(gtx, toolkit, size, settings.CursorStyle) })),
			)
		})
	})
}

func terminalCard(gtx Context, toolkit *kit.Kit, content ui.Widget) Dimensions {
	th := toolkit.Th
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	rec := op.Record(gtx.Ops)
	dims := content(gtx)
	call := rec.Stop()
	area := image.Rectangle{Max: dims.Size}
	radius := gtx.Dp(th.RadiusLarge)
	kit.RRect(gtx, area, radius, th.Background)
	kit.Border(gtx, area, radius, 1, th.Divider)
	call.Add(gtx.Ops)
	return dims
}

func cursor(gtx Context, toolkit *kit.Kit, size unit.Sp, style string) Dimensions {
	width := int(float32(gtx.Sp(size)) * cursorWidth)
	height := int(float32(gtx.Sp(size)) * cursorHeight)
	thin := gtx.Dp(cursorThin)
	area := image.Rect(0, 0, width, height)

	switch style {
	case config.CursorBar:
		area.Max.X = thin
	case config.CursorUnderline:
		area.Min.Y = height - thin
	}

	defer clip.Rect(area).Push(gtx.Ops).Pop()
	kit.Rect(gtx, area, toolkit.Th.Cursor)
	return Dimensions{Size: image.Pt(width, height)}
}
