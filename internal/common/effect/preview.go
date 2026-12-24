package effect

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/format"
)

const (
	previewWait   = 500 * time.Millisecond
	previewClimb  = 2800 * time.Millisecond
	previewRest   = 1500 * time.Millisecond
	previewHeight = unit.Dp(36)
	previewName   = "backup.tar.gz"
	previewSize   = 1_468_006
)

func previewRow(style string, since time.Duration) Row {
	at := since % (previewWait + previewClimb + previewRest)
	row := Row{Style: style, Name: previewName, Size: previewSize}

	if at < previewWait {
		row.Waiting = true
		return row
	}

	if at < previewWait+previewClimb {
		row.Shown = float32(at-previewWait) / float32(previewClimb)
		return row
	}

	row.Shown, row.Done, row.Since = 1, true, at-previewWait-previewClimb
	return row
}

func Preview(ui *kit.Kit, gtx Context, style string, since time.Duration) Dimensions {
	th := ui.Th
	row := previewRow(style, since)
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(previewHeight))
	gtx.Constraints = layout.Exact(size)
	kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.RadiusSmall), th.Editor)
	row.Under(gtx, th, size)
	keepMoving(gtx, true)

	return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return row.Icon(gtx, th, icons.File, th.TextMuted) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx Context) Dimensions { return row.Label(ui, gtx) }),
			layout.Rigid(func(gtx Context) Dimensions {
				if !row.Done {
					return row.Detail(ui, gtx)
				}

				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 1}, format.Size(previewSize))
			}),
		)
	})
}
