package kit

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	sliderHeight = unit.Dp(24)
	sliderTrack  = unit.Dp(4)
	sliderKnob   = unit.Dp(7)
)

type Slider struct {
	Value   float32
	changed bool
	width   int
}

type SliderOpts struct {
	Min, Max, Step float32
	Width          unit.Dp
}

func (slider *Slider) Changed() bool {
	changed := slider.changed
	slider.changed = false
	return changed
}

func (ui *Kit) Slider(gtx Context, slider *Slider, opts SliderOpts) Dimensions {
	th := ui.Th
	size := image.Pt(gtx.Dp(opts.Width), gtx.Dp(sliderHeight))
	knobRadius := gtx.Dp(sliderKnob)
	span := max(size.X-2*knobRadius, 1)

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: slider, Kinds: pointer.Press | pointer.Drag})

		if !ok {
			break
		}

		pointerEvent, isPointer := ev.(pointer.Event)

		if !isPointer {
			continue
		}

		share := min(max((pointerEvent.Position.X-float32(knobRadius))/float32(span), 0), 1)
		value := opts.Min + share*(opts.Max-opts.Min)

		if opts.Step > 0 {
			value = opts.Min + float32(math.Round(float64((value-opts.Min)/opts.Step)))*opts.Step
		}

		if value != slider.Value {
			slider.Value, slider.changed = value, true
		}
	}

	share := float32(0)

	if opts.Max > opts.Min {
		share = min(max((slider.Value-opts.Min)/(opts.Max-opts.Min), 0), 1)
	}

	track := gtx.Dp(sliderTrack)
	top := (size.Y - track) / 2
	centerX := knobRadius + int(share*float32(span))
	RRect(gtx, image.Rect(knobRadius, top, size.X-knobRadius, top+track), track/2, th.FieldLine)
	RRect(gtx, image.Rect(knobRadius, top, centerX, top+track), track/2, th.Accent)

	circle := clip.Ellipse{Min: image.Pt(centerX-knobRadius, size.Y/2-knobRadius), Max: image.Pt(centerX+knobRadius, size.Y/2+knobRadius)}
	paint.FillShape(gtx.Ops, th.Text, circle.Op(gtx.Ops))

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, slider)
	pointer.CursorPointer.Add(gtx.Ops)
	area.Pop()

	return Dimensions{Size: size}
}
