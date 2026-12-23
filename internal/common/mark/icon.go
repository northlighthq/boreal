package mark

import (
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/vector"
)

const (
	iconCornerShare = 0.22
	iconMarkShare   = 0.62
	iconCurve       = 0.5523
)

var (
	IconDarkPlate  = color.NRGBA{R: 0x14, G: 0x14, B: 0x14, A: 0xff}
	IconDarkGlyph  = color.NRGBA{R: 0xee, G: 0xee, B: 0xee, A: 0xff}
	IconLightPlate = color.NRGBA{R: 0xf4, G: 0xf4, B: 0xf4, A: 0xff}
	IconLightGlyph = color.NRGBA{R: 0x14, G: 0x14, B: 0x14, A: 0xff}
)

func IconColors(light bool) (plate, glyph color.NRGBA) {
	if light {
		return IconLightPlate, IconLightGlyph
	}

	return IconDarkPlate, IconDarkGlyph
}

func AppIcon(size int, light bool) *image.NRGBA {
	plate, glyph := IconColors(light)
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	side := float32(size)

	plateShape := vector.NewRasterizer(size, size)
	roundedSquare(plateShape, side, side*iconCornerShare)
	fillMask(out, plateShape, plate)

	glyphShape := vector.NewRasterizer(size, size)
	width := side * iconMarkShare
	scale := width / midnightWidth
	left := (side - width) / 2
	top := (side - midnightHigh*scale) / 2
	traceSteps(glyphShape, scale, left, top, 0, 0, 0, wave)
	traceSteps(glyphShape, scale, left, top, waveStep, 0, 0, wave)
	traceSteps(glyphShape, scale, left, top, 0, 696, 0, block)
	fillMask(out, glyphShape, glyph)
	return out
}

func roundedSquare(shape *vector.Rasterizer, side, radius float32) {
	handle := radius * (1 - iconCurve)
	shape.MoveTo(radius, 0)
	shape.LineTo(side-radius, 0)
	shape.CubeTo(side-handle, 0, side, handle, side, radius)
	shape.LineTo(side, side-radius)
	shape.CubeTo(side, side-handle, side-handle, side, side-radius, side)
	shape.LineTo(radius, side)
	shape.CubeTo(handle, side, 0, side-handle, 0, side-radius)
	shape.LineTo(0, radius)
	shape.CubeTo(0, handle, handle, 0, radius, 0)
	shape.ClosePath()
}

func traceSteps(shape *vector.Rasterizer, scale, left, top, shift, startX, startY float32, steps []step) {
	at := func(x, y float32) (float32, float32) { return left + (x+shift)*scale, top + y*scale }
	shape.MoveTo(at(startX, startY))

	for _, current := range steps {
		values := current.points

		if current.cubic {
			x1, y1 := at(values[0], values[1])
			x2, y2 := at(values[2], values[3])
			x3, y3 := at(values[4], values[5])
			shape.CubeTo(x1, y1, x2, y2, x3, y3)
			continue
		}

		shape.LineTo(at(values[0], values[1]))
	}

	shape.ClosePath()
}

func fillMask(out *image.NRGBA, shape *vector.Rasterizer, fill color.NRGBA) {
	mask := image.NewAlpha(out.Rect)
	shape.DrawOp = draw.Src
	shape.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	source := image.NewUniform(fill)
	draw.DrawMask(out, out.Rect, source, image.Point{}, mask, image.Point{}, draw.Over)
}
