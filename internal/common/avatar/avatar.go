package avatar

import (
	"image"
	"image/color"
	"math"
	"unicode/utf16"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

const (
	viewBox      = 36
	strokeWidth  = 1
	bezierCircle = 0.5523
	eyeWidth     = 1.5
	eyeHeight    = 2
	eyeTop       = 14
	mouthTop     = 19
)

var Palette = []color.NRGBA{
	rgb(0x92a1c6),
	rgb(0x146a7c),
	rgb(0xf0ab3d),
	rgb(0xc271b4),
	rgb(0xc20d90),
}

type beam struct {
	wrapperColor      color.NRGBA
	faceColor         color.NRGBA
	backgroundColor   color.NRGBA
	wrapperTranslateX float32
	wrapperTranslateY float32
	wrapperRotate     float32
	wrapperScale      float32
	isMouthOpen       bool
	isCircle          bool
	eyeSpread         float32
	mouthSpread       float32
	faceRotate        float32
	faceTranslateX    float32
	faceTranslateY    float32
}

func beamFor(name string, colors []color.NRGBA) beam {
	number := hashCode(name)
	count := int64(len(colors))
	wrapperColor := colors[number%count]

	wrapperTranslateX := unit(number, 10, 1)
	if wrapperTranslateX < 5 {
		wrapperTranslateX += viewBox / 9
	}

	wrapperTranslateY := unit(number, 10, 2)
	if wrapperTranslateY < 5 {
		wrapperTranslateY += viewBox / 9
	}

	faceTranslateX := unit(number, 8, 1)
	if wrapperTranslateX > viewBox/6 {
		faceTranslateX = wrapperTranslateX / 2
	}

	faceTranslateY := unit(number, 7, 2)
	if wrapperTranslateY > viewBox/6 {
		faceTranslateY = wrapperTranslateY / 2
	}

	return beam{
		wrapperColor:      wrapperColor,
		faceColor:         contrast(wrapperColor),
		backgroundColor:   colors[(number+13)%count],
		wrapperTranslateX: wrapperTranslateX,
		wrapperTranslateY: wrapperTranslateY,
		wrapperRotate:     unit(number, 360, 0),
		wrapperScale:      1 + unit(number, viewBox/12, 0)/10,
		isMouthOpen:       even(number, 2),
		isCircle:          even(number, 1),
		eyeSpread:         unit(number, 5, 0),
		mouthSpread:       unit(number, 3, 0),
		faceRotate:        unit(number, 10, 3),
		faceTranslateX:    faceTranslateX,
		faceTranslateY:    faceTranslateY,
	}
}

func Layout(gtx layout.Context, name string, size int) layout.Dimensions {
	return LayoutColors(gtx, name, size, Palette)
}

func LayoutColors(gtx layout.Context, name string, size int, colors []color.NRGBA) layout.Dimensions {
	data := beamFor(name, colors)
	ops := gtx.Ops
	center := f32.Pt(viewBox/2, viewBox/2)

	mask := clip.Ellipse(image.Rectangle{Max: image.Pt(size, size)}).Push(ops)
	view := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(float32(size)/viewBox, float32(size)/viewBox))).Push(ops)

	paint.FillShape(ops, data.backgroundColor, roundedRect(ops, 0, 0, viewBox, viewBox, 0))

	wrapperRadius := float32(viewBox / 6)
	if data.isCircle {
		wrapperRadius = viewBox
	}

	wrapper := f32.Affine2D{}.
		Scale(f32.Point{}, f32.Pt(data.wrapperScale, data.wrapperScale)).
		Rotate(center, radians(data.wrapperRotate)).
		Offset(f32.Pt(data.wrapperTranslateX, data.wrapperTranslateY))
	wrapperTransform := op.Affine(wrapper).Push(ops)
	paint.FillShape(ops, data.wrapperColor, roundedRect(ops, 0, 0, viewBox, viewBox, wrapperRadius))
	wrapperTransform.Pop()

	face := f32.Affine2D{}.
		Rotate(center, radians(data.faceRotate)).
		Offset(f32.Pt(data.faceTranslateX, data.faceTranslateY))
	faceTransform := op.Affine(face).Push(ops)
	drawMouth(ops, data)
	paint.FillShape(ops, data.faceColor, roundedRect(ops, 14-data.eyeSpread, eyeTop, eyeWidth, eyeHeight, 1))
	paint.FillShape(ops, data.faceColor, roundedRect(ops, 20+data.eyeSpread, eyeTop, eyeWidth, eyeHeight, 1))
	faceTransform.Pop()

	view.Pop()
	mask.Pop()
	return layout.Dimensions{Size: image.Pt(size, size)}
}

func drawMouth(ops *op.Ops, data beam) {
	top := mouthTop + data.mouthSpread

	if data.isMouthOpen {
		var path clip.Path
		path.Begin(ops)
		path.MoveTo(f32.Pt(15, top))
		path.CubeTo(f32.Pt(17, top+1), f32.Pt(19, top+1), f32.Pt(21, top))
		paint.FillShape(ops, data.faceColor, clip.Stroke{Path: path.End(), Width: strokeWidth}.Op())
		paint.FillShape(ops, data.faceColor, ellipse(ops, 15, top, strokeWidth/2, strokeWidth/2))
		paint.FillShape(ops, data.faceColor, ellipse(ops, 21, top, strokeWidth/2, strokeWidth/2))
		return
	}

	const left, right, depth = 13, 23, 3.75
	handleX, handleY := float32((right-left)/2*bezierCircle), float32(depth*bezierCircle)
	middle := float32((left + right) / 2)

	var path clip.Path
	path.Begin(ops)
	path.MoveTo(f32.Pt(left, top))
	path.CubeTo(f32.Pt(left, top+handleY), f32.Pt(middle-handleX, top+depth), f32.Pt(middle, top+depth))
	path.CubeTo(f32.Pt(middle+handleX, top+depth), f32.Pt(right, top+handleY), f32.Pt(right, top))
	path.Close()
	paint.FillShape(ops, data.faceColor, clip.Outline{Path: path.End()}.Op())
}

func roundedRect(ops *op.Ops, x, y, width, height, radius float32) clip.Op {
	radius = min(radius, width/2, height/2)
	handle := radius * (1 - bezierCircle)
	right, bottom := x+width, y+height

	var path clip.Path
	path.Begin(ops)
	path.MoveTo(f32.Pt(x+radius, y))
	path.LineTo(f32.Pt(right-radius, y))
	path.CubeTo(f32.Pt(right-handle, y), f32.Pt(right, y+handle), f32.Pt(right, y+radius))
	path.LineTo(f32.Pt(right, bottom-radius))
	path.CubeTo(f32.Pt(right, bottom-handle), f32.Pt(right-handle, bottom), f32.Pt(right-radius, bottom))
	path.LineTo(f32.Pt(x+radius, bottom))
	path.CubeTo(f32.Pt(x+handle, bottom), f32.Pt(x, bottom-handle), f32.Pt(x, bottom-radius))
	path.LineTo(f32.Pt(x, y+radius))
	path.CubeTo(f32.Pt(x, y+handle), f32.Pt(x+handle, y), f32.Pt(x+radius, y))
	path.Close()
	return clip.Outline{Path: path.End()}.Op()
}

func ellipse(ops *op.Ops, x, y, radiusX, radiusY float32) clip.Op {
	return roundedRect(ops, x-radiusX, y-radiusY, radiusX*2, radiusY*2, max(radiusX, radiusY))
}

func hashCode(name string) int64 {
	var hash int32

	for _, character := range utf16.Encode([]rune(name)) {
		hash = (hash << 5) - hash + int32(character)
	}

	return int64(math.Abs(float64(hash)))
}

func digit(number int64, position int) int64 {
	return number / int64(math.Pow10(position)) % 10
}

func even(number int64, position int) bool {
	return digit(number, position)%2 == 0
}

func unit(number int64, span int64, position int) float32 {
	value := float32(number % span)

	if position > 0 && even(number, position) {
		return -value
	}

	return value
}

func contrast(fill color.NRGBA) color.NRGBA {
	brightness := (int(fill.R)*299 + int(fill.G)*587 + int(fill.B)*114) / 1000

	if brightness >= 128 {
		return color.NRGBA{A: 0xff}
	}

	return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
}

func radians(degrees float32) float32 {
	return degrees * math.Pi / 180
}

func rgb(value uint32) color.NRGBA {
	return color.NRGBA{R: uint8(value >> 16), G: uint8(value >> 8), B: uint8(value), A: 0xff}
}
