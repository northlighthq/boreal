package termview

import (
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/windgatesh/vt/input"
)

const (
	touchSlop     = unit.Dp(8)
	flingMin      = unit.Dp(300)
	flingStop     = unit.Dp(30)
	flingFriction = 3.5
	flingSmooth   = 0.6
	flingStale    = 80 * time.Millisecond
	flingMaxStep  = 50 * time.Millisecond
)

type touchState struct {
	active bool
	moved  bool
	start  f32.Point
	last   f32.Point
	at     time.Duration
	vel    float32
}

type flingState struct {
	vel  float32
	last time.Time
}

func (view *View) SendKey(kind input.Key, mods input.Mod) {
	view.send(input.EncodeKey(kind, mods, view.modes))
}

func (view *View) ShowKeyboard() {
	view.wantFocus = true
	view.wantKeyboard = true
}

func (view *View) handleTouch(gtx layout.Context, pointerEvent pointer.Event) bool {
	if !view.set.Touch || pointerEvent.Source != pointer.Touch {
		return false
	}

	switch pointerEvent.Kind {
	case pointer.Press:
		view.fling = flingState{}
		view.touch = touchState{active: true, start: pointerEvent.Position, last: pointerEvent.Position, at: pointerEvent.Time}
	case pointer.Drag:
		if !view.touch.active {
			return true
		}

		if !view.touch.moved {
			dy := pointerEvent.Position.Y - view.touch.start.Y

			if dy < 0 {
				dy = -dy
			}

			if dy < float32(gtx.Dp(touchSlop)) {
				return true
			}

			view.touch.moved = true
		}

		dy := pointerEvent.Position.Y - view.touch.last.Y

		if dt := (pointerEvent.Time - view.touch.at).Seconds(); dt > 0 {
			view.touch.vel = flingSmooth*(dy/float32(dt)) + (1-flingSmooth)*view.touch.vel
		}

		view.touch.last, view.touch.at = pointerEvent.Position, pointerEvent.Time
		view.scroll(pointer.Event{Position: pointerEvent.Position, Scroll: f32.Pt(0, -dy), Source: pointer.Touch})
	case pointer.Release, pointer.Cancel:
		if view.touch.active && !view.touch.moved && pointerEvent.Kind == pointer.Release {
			view.ShowKeyboard()
		}

		fresh := pointerEvent.Time-view.touch.at < flingStale
		vel := view.touch.vel

		if pointerEvent.Kind == pointer.Release && view.touch.moved && fresh && abs32(vel) > float32(gtx.Dp(flingMin)) && view.scrollsBack() {
			view.fling = flingState{vel: vel, last: gtx.Now}
			gtx.Execute(op.InvalidateCmd{})
		}

		view.touch = touchState{}
	}

	return true
}

func (view *View) scrollsBack() bool {
	return !view.modes.AltScreen && !view.reporting(0)
}

func (view *View) applyFling(gtx layout.Context) {
	if view.fling.vel == 0 {
		return
	}

	if !view.scrollsBack() {
		view.fling = flingState{}
		return
	}

	dt := min(gtx.Now.Sub(view.fling.last), flingMaxStep)
	view.fling.last = gtx.Now
	secs := float32(dt.Seconds())
	before := view.offset
	view.scroll(pointer.Event{Scroll: f32.Pt(0, -view.fling.vel*secs), Source: pointer.Touch})
	view.fling.vel *= float32(math.Exp(-flingFriction * float64(secs)))
	stalled := before == view.offset && view.offset == 0 && view.fling.vel < 0

	if abs32(view.fling.vel) < float32(gtx.Dp(flingStop)) || stalled {
		view.fling = flingState{}
		return
	}

	gtx.Execute(op.InvalidateCmd{})
}

func abs32(fraction float32) float32 {
	if fraction < 0 {
		return -fraction
	}

	return fraction
}

func (view *View) inputHint() key.InputHint {
	if view.set.Touch {
		return key.HintPassword
	}

	return key.HintAny
}

func (view *View) describe(gtx layout.Context, fresh bool) {
	if !view.set.Touch {
		return
	}

	if fresh {
		view.spoken = view.VisibleText()
	}

	semantic.DescriptionOp("Terminal").Add(gtx.Ops)
	semantic.LabelOp(view.spoken).Add(gtx.Ops)
}

func (view *View) applyKeyboard(gtx layout.Context) {
	if !view.wantKeyboard {
		return
	}

	view.wantKeyboard = false
	gtx.Execute(key.SoftKeyboardCmd{Show: true})
}
