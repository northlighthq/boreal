package settings

import (
	"image"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

var tabStyles = []string{"classic", "pill", "underline"}

var backdropKinds = []string{config.BackdropNone, config.BackdropMica, config.BackdropAcrylic}

func index(list []string, value string) int {
	for index, text := range list {
		if strings.EqualFold(text, value) {
			return index
		}
	}

	return 0
}

func (dialog *Dialog) swatches(app base.Host, gtx Context) Dimensions {
	ui := app.Kit()
	th := ui.Th
	base := theme.New(theme.Names[dialog.theme.Value]).Accent
	children := make([]layout.FlexChild, 0, len(theme.Accents)*2)

	for index, sw := range theme.Accents {
		if dialog.accents[index].Clicked(gtx) {
			dialog.accent = sw.Value
		}

		tint := base

		if sw.Value != "" {
			tint = theme.Build(theme.Names[dialog.theme.Value], theme.Options{Accent: sw.Value}).Accent
		}

		on := dialog.accent == sw.Value

		if index > 0 {
			children = append(children, layout.Rigid(kit.Gap(6)))
		}

		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			return dialog.accents[index].Layout(gtx, func(gtx Context) Dimensions {
				points := gtx.Dp(24)
				size := image.Pt(points, points)
				hv := ui.Hover(gtx, kit.Key(&dialog.accents[index], 0), dialog.accents[index].Hovered())
				sel := ui.Animated(gtx, kit.Key(&dialog.accents[index], 1), kit.B2F(on), kit.Normal)

				if sel > 0 {
					kit.RRect(gtx, image.Rectangle{Max: size}, points/2, kit.Fade(th.Text, sel))
					in := gtx.Dp(2)
					kit.RRect(gtx, image.Rect(in, in, points-in, points-in), points/2-in, th.Popup)
				}

				in := int(float32(gtx.Dp(4))*sel + float32(gtx.Dp(2))*(1-sel) - float32(gtx.Dp(1))*hv)
				kit.RRect(gtx, image.Rect(in, in, points-in, points-in), points/2-in, tint)
				kit.Cursor(gtx, size, pointer.CursorPointer)
				return Dimensions{Size: size}
			})
		}))
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}
