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

func (d *dissolve) begin() *op.Ops {
	if !d.running {
		d.live = 1 - d.live
	}

	return &d.buffers[d.live]
}

func (d *dissolve) finish(gtx C, scene op.CallOp, locked bool) {
	d.track(gtx.Now, locked)
	d.last = scene
	shown := d.progress(gtx.Now)

	if shown >= 1 {
		d.stop()
		scene.Add(gtx.Ops)
		return
	}

	below, above, opacity := scene, d.frozen, 1-shown

	if locked {
		below, above, opacity = d.frozen, scene, shown
	}

	below.Add(gtx.Ops)
	layer := paint.PushOpacity(gtx.Ops, opacity)
	above.Add(gtx.Ops)
	layer.Pop()
	gtx.Execute(op.InvalidateCmd{})
}

func (d *dissolve) track(now time.Time, locked bool) {
	changed := d.drawn && locked != d.locked
	d.drawn, d.locked = true, locked

	if !changed {
		return
	}

	animate := !d.running && !d.instant
	d.stop()
	d.instant = false

	if animate {
		d.running, d.since, d.frozen = true, now, d.last
	}
}

func (d *dissolve) progress(now time.Time) float32 {
	if !d.running {
		return 1
	}

	t := min(max(float32(now.Sub(d.since))/float32(dissolveTime), 0), 1)
	return t * t * (3 - 2*t)
}

func (d *dissolve) stop() {
	if !d.running {
		return
	}

	d.running, d.frozen = false, op.CallOp{}
	d.buffers[1-d.live].Reset()
}
