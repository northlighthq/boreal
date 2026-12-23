package mark

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/theme"
)

const (
	auroraUnits   = 256
	midnightWidth = 810
	midnightHigh  = 378
	waveStep      = 330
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
		{cubic: true, points: []float32{40, 0, 77.7, 17.6, 113.2, 52.9}},
		{points: []float32{196.8, 136.1}},
		{cubic: true, points: []float32{232.3, 171.4, 275, 189, 310, 189}},
		{points: []float32{310, 378}},
		{cubic: true, points: []float32{275, 378, 232.3, 360.4, 196.8, 325.1}},
		{points: []float32{113.2, 241.9}},
		{cubic: true, points: []float32{77.7, 206.6, 40, 189, 0, 189}},
	}

	block = []step{
		{points: []float32{774, 0}},
		{cubic: true, points: []float32{793.9, 0, 810, 16.1, 810, 36}},
		{points: []float32{810, 153}},
		{cubic: true, points: []float32{810, 172.9, 793.9, 189, 774, 189}},
		{points: []float32{696, 189}},
		{cubic: true, points: []float32{676.1, 189, 660, 172.9, 660, 153}},
		{points: []float32{660, 36}},
		{cubic: true, points: []float32{660, 16.1, 676.1, 0, 696, 0}},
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

	fillSteps(gtx, scale, 0, f32.Pt(0, 0), wave, fill)
	fillSteps(gtx, scale, waveStep, f32.Pt(0, 0), wave, fill)
	fillSteps(gtx, scale, 0, f32.Pt(696, 0), block, fill)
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
