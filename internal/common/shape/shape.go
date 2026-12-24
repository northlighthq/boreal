package shape

import (
	"image"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
)

func Ring(ops *op.Ops, area image.Rectangle, radius, width float32) clip.PathSpec {
	x0, y0, x1, y1 := float32(area.Min.X), float32(area.Min.Y), float32(area.Max.X), float32(area.Max.Y)
	var outline clip.Path
	outline.Begin(ops)
	roundRect(&outline, x0, y0, x1, y1, radius, false)
	roundRect(&outline, x0+width, y0+width, x1-width, y1-width, max(radius-width, 0), true)
	return outline.End()
}

func roundRect(outline *clip.Path, x0, y0, x1, y1, rad float32, reverse bool) {
	if x1 <= x0 || y1 <= y0 {
		return
	}

	rad = min(rad, (x1-x0)/2, (y1-y0)/2)
	center := rad * 0.4477
	pt := f32.Pt

	if !reverse {
		outline.MoveTo(pt(x0+rad, y0))
		outline.LineTo(pt(x1-rad, y0))
		outline.CubeTo(pt(x1-center, y0), pt(x1, y0+center), pt(x1, y0+rad))
		outline.LineTo(pt(x1, y1-rad))
		outline.CubeTo(pt(x1, y1-center), pt(x1-center, y1), pt(x1-rad, y1))
		outline.LineTo(pt(x0+rad, y1))
		outline.CubeTo(pt(x0+center, y1), pt(x0, y1-center), pt(x0, y1-rad))
		outline.LineTo(pt(x0, y0+rad))
		outline.CubeTo(pt(x0, y0+center), pt(x0+center, y0), pt(x0+rad, y0))
	} else {
		outline.MoveTo(pt(x0+rad, y0))
		outline.CubeTo(pt(x0+center, y0), pt(x0, y0+center), pt(x0, y0+rad))
		outline.LineTo(pt(x0, y1-rad))
		outline.CubeTo(pt(x0, y1-center), pt(x0+center, y1), pt(x0+rad, y1))
		outline.LineTo(pt(x1-rad, y1))
		outline.CubeTo(pt(x1-center, y1), pt(x1, y1-center), pt(x1, y1-rad))
		outline.LineTo(pt(x1, y0+rad))
		outline.CubeTo(pt(x1, y0+center), pt(x1-center, y0), pt(x1-rad, y0))
	}

	outline.Close()
}
