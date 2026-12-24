package kit

import (
	"image"
	"image/color"

	"gioui.org/op"
	"gioui.org/unit"
)

type SurfaceOpts struct {
	Radius unit.Dp
	Fill   color.NRGBA
	Shadow bool
}

func (ui *Kit) Surface(gtx Context, surfaceOpts SurfaceOpts, content Widget) Dimensions {
	macro := op.Record(gtx.Ops)
	dims := content(gtx)
	call := macro.Stop()

	ui.SurfaceRect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(surfaceOpts.Radius), surfaceOpts.Fill, surfaceOpts.Shadow)
	call.Add(gtx.Ops)
	return dims
}

func (ui *Kit) SurfaceRect(gtx Context, area image.Rectangle, radius int, fill color.NRGBA, shadow bool) {
	if shadow {
		off := op.Offset(area.Min).Push(gtx.Ops)
		ui.shadow(gtx, area.Size(), radius)
		off.Pop()
	}

	if fill.A > 0 {
		RRect(gtx, area, radius, fill)
	}

	Border(gtx, area, radius, 1, ui.Th.Border)
}
