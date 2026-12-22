package mark

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/northlighthq/boreal/internal/common/theme"
)

const (
	auroraUnits   = 256
	midnightWidth = 798
	midnightHigh  = 378
	waveStep      = 308
	auroraIcon    = 20
	midnightIcon  = 16
)

type step struct {
	cubic  bool
	points []float32
}

var (
	Aurora   = color.NRGBA{R: 0x3B, G: 0xD3, B: 0x9A, A: 0xFF}
	Midnight = color.NRGBA{R: 0xEA, G: 0xEA, B: 0xEA, A: 0xFF}

	auroraShapes = [][]float32{
		{0, 48, 96, 48, 96, 208, 160, 208, 160, 256, 0, 256},
		{96, 0, 256, 0, 256, 208, 160, 208, 160, 48, 96, 48},
	}

	wave = []step{
		{cubic: true, points: []float32{35, 188, 65, 170, 80, 145}},
		{cubic: true, points: []float32{125, 65, 205, 5, 310, 0}},
		{points: []float32{310, 188}},
		{cubic: true, points: []float32{275, 188, 245, 205, 230, 235}},
		{cubic: true, points: []float32{185, 315, 105, 372, 0, 378}},
	}

	block = []step{
		{points: []float32{756, 188}},
		{cubic: true, points: []float32{779, 188, 798, 207, 798, 230}},
		{points: []float32{798, 378}},
		{points: []float32{616, 378}},
	}
)

func Layout(gtx layout.Context, themeName string, size unit.Dp) layout.Dimensions {
	return Paint(gtx, themeName, size, Aurora)
}

func Paint(gtx layout.Context, themeName string, size unit.Dp, fill color.NRGBA) layout.Dimensions {
	dimensions := Size(gtx, themeName, size)

	if themeName == theme.Midnight {
		paintMidnight(gtx, dimensions.Y, Midnight)
		return layout.Dimensions{Size: dimensions}
	}

	paintAurora(gtx, dimensions.X, fill)

	return layout.Dimensions{Size: dimensions}
}

func Size(gtx layout.Context, themeName string, size unit.Dp) image.Point {
	height := gtx.Dp(size)

	if themeName != theme.Midnight {
		return image.Pt(height, height)
	}

	return image.Pt(height*midnightWidth/midnightHigh, height)
}

func IconSize(themeName string) unit.Dp {
	if themeName == theme.Midnight {
		return midnightIcon
	}

	return auroraIcon
}

func paintAurora(gtx layout.Context, side int, fill color.NRGBA) {
	scale := float32(side) / auroraUnits

	for _, shape := range auroraShapes {
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(f32.Pt(shape[0]*scale, shape[1]*scale))

		for index := 2; index < len(shape); index += 2 {
			path.LineTo(f32.Pt(shape[index]*scale, shape[index+1]*scale))
		}
		path.Close()
		paint.FillShape(gtx.Ops, fill, clip.Outline{Path: path.End()}.Op())
	}
}

func paintMidnight(gtx layout.Context, height int, fill color.NRGBA) {
	scale := float32(height) / midnightHigh

	fillSteps(gtx, scale, 0, f32.Pt(0, 188), wave, fill)
	fillSteps(gtx, scale, waveStep, f32.Pt(0, 188), wave, fill)
	fillSteps(gtx, scale, 0, f32.Pt(616, 188), block, fill)
}

func fillSteps(gtx layout.Context, scale, shift float32, start f32.Point, steps []step, fill color.NRGBA) {
	point := func(x, y float32) f32.Point { return f32.Pt((x+shift)*scale, y*scale) }

	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(point(start.X, start.Y))

	for _, current := range steps {
		values := current.points

		if current.cubic {
			path.CubeTo(point(values[0], values[1]), point(values[2], values[3]), point(values[4], values[5]))
			continue
		}
		path.LineTo(point(values[0], values[1]))
	}
	path.Close()
	paint.FillShape(gtx.Ops, fill, clip.Outline{Path: path.End()}.Op())
}
