package desktop

import (
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

func drawDissolve(d *dissolve, now time.Time, locked bool) *op.Ops {
	ops := d.begin()
	ops.Reset()
	macro := op.Record(ops)
	d.finish(layout.Context{Ops: ops, Now: now}, macro.Stop(), locked)
	return ops
}

func TestDissolveKeepsThePreviousFrameWhileItRuns(t *testing.T) {
	var d dissolve
	now := time.Now()
	before := drawDissolve(&d, now, false)

	for _, elapsed := range []time.Duration{0, dissolveTime / 2} {
		if drawDissolve(&d, now.Add(elapsed), true) == before {
			t.Fatalf("at %v the frozen frame was overwritten", elapsed)
		}

		if !d.running {
			t.Fatalf("at %v the dissolve had stopped", elapsed)
		}
	}

	drawDissolve(&d, now.Add(dissolveTime), true)

	if d.running || d.frozen != (op.CallOp{}) {
		t.Fatal("the old frame must be dropped once the dissolve ends")
	}
}

func TestDissolveEndsByTheClockAfterAPause(t *testing.T) {
	var d dissolve
	now := time.Now()
	drawDissolve(&d, now, false)
	drawDissolve(&d, now, true)
	drawDissolve(&d, now.Add(time.Hour), true)

	if d.running {
		t.Fatal("a paused window must come back fully locked")
	}
}

func TestInstantLockSkipsTheDissolveOnce(t *testing.T) {
	var d dissolve
	now := time.Now()
	drawDissolve(&d, now, false)
	d.instant = true
	drawDissolve(&d, now, true)

	if d.running {
		t.Fatal("an instant lock must not show the previous frame")
	}

	drawDissolve(&d, now, false)

	if !d.running {
		t.Fatal("unlocking after an instant lock should dissolve")
	}
}

func TestDissolveStartsWithoutAnimation(t *testing.T) {
	var d dissolve
	drawDissolve(&d, time.Now(), true)

	if d.running {
		t.Fatal("the first frame has nothing to dissolve from")
	}
}
