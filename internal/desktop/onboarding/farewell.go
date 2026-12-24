package onboarding

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/northlighthq/windgate/internal/common/kit"
)

const (
	stepsOut    = 300 * time.Millisecond
	revealStart = 180 * time.Millisecond
	reveal      = 420 * time.Millisecond
	stepsLift   = 12
)

func (intro *Intro) farewell(gtx Context) bool {
	th := intro.app.Kit().Th
	size := gtx.Constraints.Max
	elapsed := gtx.Now.Sub(intro.leaveAt)

	if elapsed >= revealStart+reveal {
		return intro.finish()
	}

	gtx.Execute(op.InvalidateCmd{})

	block := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &intro.blocker)
	block.Pop()

	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &intro.blocker, Kinds: pointer.Press | pointer.Release | pointer.Scroll}); !ok {
			break
		}
	}

	out := float32(ease(clamp01((elapsed - revealStart).Seconds() / reveal.Seconds())))
	kit.Rect(gtx, image.Rectangle{Max: size}, kit.Fade(th.Window, 1-out))

	fade := float32(ease(clamp01(elapsed.Seconds() / stepsOut.Seconds())))

	if fade >= 1 {
		return false
	}

	defer paint.PushOpacity(gtx.Ops, 1-fade).Pop()
	defer op.Offset(image.Pt(0, -int(fade*float32(gtx.Dp(stepsLift))))).Push(gtx.Ops).Pop()
	intro.content(gtx)
	return false
}
