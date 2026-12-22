package onboarding

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/mark"
)

const (
	stepsOut     = 280 * time.Millisecond
	markInStart  = 200 * time.Millisecond
	markIn       = 650 * time.Millisecond
	revealStart  = 1500 * time.Millisecond
	reveal       = 550 * time.Millisecond
	markStart    = 0.88
	markGrow     = 0.06
	farewellMark = 54
	textRise     = 10
)

func (d *Intro) farewell(gtx C) bool {
	k := d.h.Kit()
	th := k.Th
	size := gtx.Constraints.Max
	elapsed := gtx.Now.Sub(d.leaveAt)

	if elapsed >= revealStart+reveal {
		return d.finish()
	}

	gtx.Execute(op.InvalidateCmd{})

	block := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &d.blocker)
	block.Pop()

	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &d.blocker, Kinds: pointer.Press | pointer.Release | pointer.Scroll}); !ok {
			break
		}
	}

	out := float32(ease(clamp01((elapsed - revealStart).Seconds() / reveal.Seconds())))
	defer paint.PushOpacity(gtx.Ops, 1-out).Pop()
	kit.Rect(gtx, image.Rectangle{Max: size}, th.Window)

	if fade := clamp01(elapsed.Seconds() / stepsOut.Seconds()); fade < 1 {
		steps := paint.PushOpacity(gtx.Ops, float32(1-ease(fade)))
		d.content(gtx)
		steps.Pop()
	}

	in := float32(ease(clamp01((elapsed - markInStart).Seconds() / markIn.Seconds())))

	if in <= 0 {
		return false
	}

	rec := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: size}
	dims := layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(g,
		layout.Rigid(func(gtx C) D { return mark.Layout(gtx, th.Name, farewellMark) }),
		layout.Rigid(kit.Gap(28)),
		layout.Rigid(func(gtx C) D {
			lift := op.Offset(image.Pt(0, int((1-in)*float32(gtx.Dp(textRise))))).Push(gtx.Ops)
			defer lift.Pop()
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Size: th.TextSizeTitle, Weight: font.SemiBold}, "Welcome to Windgate")
				}),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Color: th.TextMuted}, "Your workspace is ready.")
				}),
			)
		}),
	)
	call := rec.Stop()

	scale := markStart + (1-markStart)*in + markGrow*out
	center := f32.Pt(float32(size.X)/2, float32(size.Y)/2)
	defer paint.PushOpacity(gtx.Ops, in).Pop()
	defer op.Affine(f32.Affine2D{}.Scale(center, f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt((size.X-dims.Size.X)/2, (size.Y-dims.Size.Y)/2)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return false
}
