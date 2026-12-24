package sftp

import (
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/transfer"
)

const (
	motionStep  = 16 * time.Millisecond
	checkPop    = 260 * time.Millisecond
	checkFrom   = 0.4
	checkBounce = 0.18
)

func keepMoving(gtx C) {
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(motionStep)})
}

func directionIcon(kind transfer.Kind) *icons.Icon {
	if kind == transfer.Download {
		return icons.Download
	}

	return icons.Upload
}

func poppedCheck(gtx C, size unit.Dp, c color.NRGBA, since time.Duration) D {
	px := gtx.Dp(size)
	at := min(float32(since)/float32(checkPop), 1)
	scale := checkFrom + (1-checkFrom)*kit.EaseOut(at) + checkBounce*float32(math.Sin(float64(at)*math.Pi))
	center := f32.Pt(float32(px)/2, float32(px)/2)
	defer op.Affine(f32.Affine2D{}.Scale(center, f32.Pt(scale, scale))).Push(gtx.Ops).Pop()

	if at < 1 {
		keepMoving(gtx)
	}

	return icons.Check.Layout(gtx, size, kit.Fade(c, at*2))
}

func fillColor(th *theme.Theme) color.NRGBA {
	if th.Colorful() {
		return th.Accent
	}

	return th.Text
}
