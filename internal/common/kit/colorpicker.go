package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	pickerWidth   = unit.Dp(220)
	pickerHeight  = unit.Dp(140)
	hueHeight     = unit.Dp(12)
	pickerGap     = unit.Dp(10)
	knobRadius    = unit.Dp(6)
	knobStroke    = unit.Dp(2)
	hueSegments   = 6
	degreesPerHue = 60
	fullCircle    = 360
)

type ColorPicker struct {
	hue        float32
	saturation float32
	value      float32
	square     bool
	strip      bool
	changed    bool
}

func (p *ColorPicker) Set(c color.NRGBA) {
	p.hue, p.saturation, p.value = toHSV(c)
}

func (p *ColorPicker) Color() color.NRGBA {
	return fromHSV(p.hue, p.saturation, p.value)
}

func (p *ColorPicker) Changed() bool {
	changed := p.changed
	p.changed = false
	return changed
}

func (k *Kit) ColorPicker(gtx C, p *ColorPicker) D {
	width, height, strip, gap := gtx.Dp(pickerWidth), gtx.Dp(pickerHeight), gtx.Dp(hueHeight), gtx.Dp(pickerGap)
	p.handle(gtx, &p.square, image.Pt(width, height), func(position f32.Point) {
		p.saturation = clamp01(position.X / float32(width))
		p.value = 1 - clamp01(position.Y/float32(height))
	})

	radius := gtx.Dp(k.Th.RadiusSmall)
	square := image.Rectangle{Max: image.Pt(width, height)}
	k.paintSquare(gtx, square, radius, p.hue)
	knob(gtx, f32.Pt(p.saturation*float32(width), (1-p.value)*float32(height)), p.Color())

	below := op.Offset(image.Pt(0, height+gap)).Push(gtx.Ops)
	p.handle(gtx, &p.strip, image.Pt(width, strip), func(position f32.Point) {
		p.hue = clamp01(position.X/float32(width)) * fullCircle
	})
	paintHueStrip(gtx, image.Rectangle{Max: image.Pt(width, strip)}, strip/2)
	knob(gtx, f32.Pt(p.hue/fullCircle*float32(width), float32(strip)/2), fromHSV(p.hue, 1, 1))
	below.Pop()

	return D{Size: image.Pt(width, height+gap+strip)}
}

func (p *ColorPicker) handle(gtx C, tag *bool, size image.Point, apply func(f32.Point)) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag})

		if !ok {
			break
		}

		if pointerEvent, isPointer := ev.(pointer.Event); isPointer {
			apply(pointerEvent.Position)
			p.changed = true
		}
	}

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	pointer.CursorCrosshair.Add(gtx.Ops)
	area.Pop()
}

func (k *Kit) paintSquare(gtx C, box image.Rectangle, radius int, hue float32) {
	defer clip.UniformRRect(box, radius).Push(gtx.Ops).Pop()
	paint.ColorOp{Color: fromHSV(hue, 1, 1)}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)

	width, height := float32(box.Dx()), float32(box.Dy())
	paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Color1: color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, Stop2: f32.Pt(width, 0), Color2: color.NRGBA{R: 0xff, G: 0xff, B: 0xff}}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Color1: color.NRGBA{}, Stop2: f32.Pt(0, height), Color2: color.NRGBA{A: 0xff}}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func paintHueStrip(gtx C, box image.Rectangle, radius int) {
	defer clip.UniformRRect(box, radius).Push(gtx.Ops).Pop()
	segment := float32(box.Dx()) / hueSegments

	for index := 0; index < hueSegments; index++ {
		left := segment * float32(index)
		piece := clip.Rect{Min: image.Pt(int(left), 0), Max: image.Pt(int(math.Ceil(float64(left+segment))), box.Dy())}.Push(gtx.Ops)
		paint.LinearGradientOp{
			Stop1: f32.Pt(left, 0), Color1: fromHSV(float32(index*degreesPerHue), 1, 1),
			Stop2: f32.Pt(left+segment, 0), Color2: fromHSV(float32((index+1)*degreesPerHue), 1, 1),
		}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		piece.Pop()
	}
}

func knob(gtx C, center f32.Point, fill color.NRGBA) {
	radius := float32(gtx.Dp(knobRadius))
	circle := clip.Ellipse{Min: image.Pt(int(center.X-radius), int(center.Y-radius)), Max: image.Pt(int(center.X+radius), int(center.Y+radius))}
	paint.FillShape(gtx.Ops, fill, circle.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, clip.Stroke{Path: circle.Path(gtx.Ops), Width: float32(gtx.Dp(knobStroke))}.Op())
}

func toHSV(c color.NRGBA) (hue, saturation, value float32) {
	red, green, blue := float32(c.R)/0xff, float32(c.G)/0xff, float32(c.B)/0xff
	highest := max(red, green, blue)
	lowest := min(red, green, blue)
	spread := highest - lowest
	value = highest

	if highest > 0 {
		saturation = spread / highest
	}

	if spread == 0 {
		return 0, saturation, value
	}

	switch highest {
	case red:
		hue = degreesPerHue * float32(math.Mod(float64((green-blue)/spread), hueSegments))
	case green:
		hue = degreesPerHue * ((blue-red)/spread + 2)
	default:
		hue = degreesPerHue * ((red-green)/spread + 4)
	}

	if hue < 0 {
		hue += fullCircle
	}

	return hue, saturation, value
}

func fromHSV(hue, saturation, value float32) color.NRGBA {
	chroma := value * saturation
	sector := float64(hue) / degreesPerHue
	second := chroma * float32(1-math.Abs(math.Mod(sector, 2)-1))
	var red, green, blue float32

	switch int(sector) % hueSegments {
	case 0:
		red, green = chroma, second
	case 1:
		red, green = second, chroma
	case 2:
		green, blue = chroma, second
	case 3:
		green, blue = second, chroma
	case 4:
		red, blue = second, chroma
	default:
		red, blue = chroma, second
	}

	base := value - chroma
	channel := func(part float32) uint8 { return uint8(math.Round(float64(clamp01(part+base) * 0xff))) }

	return color.NRGBA{R: channel(red), G: channel(green), B: channel(blue), A: 0xff}
}

func clamp01(value float32) float32 {
	return min(max(value, 0), 1)
}
