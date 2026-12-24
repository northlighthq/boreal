package desktop

import (
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

func drawDissolve(dissolve *dissolve, now time.Time, locked bool) *op.Ops {
	ops := dissolve.begin()
	ops.Reset()
	macro := op.Record(ops)
	dissolve.finish(layout.Context{Ops: ops, Now: now}, macro.Stop(), locked)
	return ops
}

func TestDissolveKeepsThePreviousFrameWhileItRuns(t *testing.T) {
	var effect dissolve
	now := time.Now()
	before := drawDissolve(&effect, now, false)

	for _, elapsed := range []time.Duration{0, dissolveTime / 2} {
		if drawDissolve(&effect, now.Add(elapsed), true) == before {
			t.Fatalf("at %v the frozen frame was overwritten", elapsed)
		}

		if !effect.running {
			t.Fatalf("at %v the dissolve had stopped", elapsed)
		}
	}

	drawDissolve(&effect, now.Add(dissolveTime), true)

	if effect.running || effect.frozen != (op.CallOp{}) {
		t.Fatal("the old frame must be dropped once the dissolve ends")
	}
}

func TestDissolveEndsByTheClockAfterAPause(t *testing.T) {
	var effect dissolve
	now := time.Now()
	drawDissolve(&effect, now, false)
	drawDissolve(&effect, now, true)
	drawDissolve(&effect, now.Add(time.Hour), true)

	if effect.running {
		t.Fatal("a paused window must come back fully locked")
	}
}

func TestInstantLockSkipsTheDissolveOnce(t *testing.T) {
	var effect dissolve
	now := time.Now()
	drawDissolve(&effect, now, false)
	effect.instant = true
	drawDissolve(&effect, now, true)

	if effect.running {
		t.Fatal("an instant lock must not show the previous frame")
	}

	drawDissolve(&effect, now, false)

	if !effect.running {
		t.Fatal("unlocking after an instant lock should dissolve")
	}
}

func TestDissolveStartsWithoutAnimation(t *testing.T) {
	var effect dissolve
	drawDissolve(&effect, time.Now(), true)

	if effect.running {
		t.Fatal("the first frame has nothing to dissolve from")
	}
}
