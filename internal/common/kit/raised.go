package kit

import (
	"image"

	"gioui.org/op"
)

const RaisedLift = 0.04

func (ui *Kit) Raised(gtx Context, content Widget) Dimensions {
	th := ui.Th
	macro := op.Record(gtx.Ops)
	dims := content(gtx)
	call := macro.Stop()
	box := image.Rectangle{Max: dims.Size}
	radius := gtx.Dp(th.Radius)
	RRect(gtx, box, radius, Lerp(th.Editor, th.Text, RaisedLift))
	call.Add(gtx.Ops)
	Border(gtx, box, radius, 1, th.Border)
	return dims
}
