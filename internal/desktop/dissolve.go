package desktop

import (
	"time"

	"gioui.org/op"
	"gioui.org/op/paint"
)

const dissolveTime = 280 * time.Millisecond

type dissolve struct {
	buffers [2]op.Ops
	live    int
	last    op.CallOp
	frozen  op.CallOp
	since   time.Time
	drawn   bool
	locked  bool
	running bool
	instant bool
}

func (dissolve *dissolve) begin() *op.Ops {
	if !dissolve.running {
		dissolve.live = 1 - dissolve.live
	}

	return &dissolve.buffers[dissolve.live]
}

func (dissolve *dissolve) finish(gtx Context, scene op.CallOp, locked bool) {
	dissolve.track(gtx.Now, locked)
	dissolve.last = scene
	shown := dissolve.progress(gtx.Now)

	if shown >= 1 {
		dissolve.stop()
		scene.Add(gtx.Ops)
		return
	}

	below, above, opacity := scene, dissolve.frozen, 1-shown

	if locked {
		below, above, opacity = dissolve.frozen, scene, shown
	}

	below.Add(gtx.Ops)
	layer := paint.PushOpacity(gtx.Ops, opacity)
	above.Add(gtx.Ops)
	layer.Pop()
	gtx.Execute(op.InvalidateCmd{})
}

func (dissolve *dissolve) track(now time.Time, locked bool) {
	changed := dissolve.drawn && locked != dissolve.locked
	dissolve.drawn, dissolve.locked = true, locked

	if !changed {
		return
	}

	animate := !dissolve.running && !dissolve.instant
	dissolve.stop()
	dissolve.instant = false

	if animate {
		dissolve.running, dissolve.since, dissolve.frozen = true, now, dissolve.last
	}
}

func (dissolve *dissolve) progress(now time.Time) float32 {
	if !dissolve.running {
		return 1
	}

	progress := min(max(float32(now.Sub(dissolve.since))/float32(dissolveTime), 0), 1)
	return progress * progress * (3 - 2*progress)
}

func (dissolve *dissolve) stop() {
	if !dissolve.running {
		return
	}

	dissolve.running, dissolve.frozen = false, op.CallOp{}
	dissolve.buffers[1-dissolve.live].Reset()
}
