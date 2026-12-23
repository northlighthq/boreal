package kit

import (
	"image"

	"gioui.org/op"
)

const RaisedLift = 0.04

func (k *Kit) Raised(gtx C, content W) D {
	th := k.Th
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
