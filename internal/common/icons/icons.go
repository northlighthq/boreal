package icons

import (
	"image"
	"image/color"
	"sync"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const viewBox = 24

type Icon struct {
	draw func(ops *op.Ops, size float32, tint color.NRGBA)
	segs []segment

	mu     sync.Mutex
	shapes map[int]shapeCache
}

type shapeCache struct {
	ops  *op.Ops
	call op.CallOp
}

func custom(fn func(ops *op.Ops, size float32, tint color.NRGBA)) *Icon {
	return &Icon{draw: fn}
}

func outlined(segs []segment) *Icon {
	return &Icon{segs: segs}
}

func (icon *Icon) Layout(gtx layout.Context, size unit.Dp, tint color.NRGBA) layout.Dimensions {
	px := gtx.Dp(size)
	gtx.Constraints = layout.Exact(image.Pt(px, px))

	if icon.draw != nil {
		icon.draw(gtx.Ops, float32(px), tint)
		return layout.Dimensions{Size: image.Pt(px, px)}
	}

	paint.ColorOp{Color: tint}.Add(gtx.Ops)
	icon.cached(px).Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(px, px)}
}

func (icon *Icon) cached(px int) op.CallOp {
	icon.mu.Lock()
	defer icon.mu.Unlock()

	if sc, ok := icon.shapes[px]; ok {
		return sc.call
	}

	if icon.shapes == nil {
		icon.shapes = map[int]shapeCache{}
	}

	ops := new(op.Ops)
	macro := op.Record(ops)
	area := clip.Outline{Path: build(ops, icon.segs, float32(px)/viewBox)}.Op().Push(ops)
	paint.PaintOp{}.Add(ops)
	area.Pop()
	sc := shapeCache{ops: ops, call: macro.Stop()}
	icon.shapes[px] = sc
	return sc.call
}

var (
	SidebarLeftClose  = mingcute("layout_leftbar_close_line")
	SidebarLeftOpen   = mingcute("layout_leftbar_open_line")
	SidebarRightClose = mingcute("layout_rightbar_close_line")
	SidebarRightOpen  = mingcute("layout_rightbar_open_line")
)

var Minimize = custom(func(ops *op.Ops, scale float32, tint color.NRGBA) {
	y := int(scale / 2)
	paint.FillShape(ops, tint, clip.Rect{Min: image.Pt(int(scale*0.3), y), Max: image.Pt(int(scale*0.7), y+1)}.Op())
})

var Maximize = custom(func(ops *op.Ops, scale float32, tint color.NRGBA) {
	area := image.Rect(int(scale*0.3), int(scale*0.3), int(scale*0.7), int(scale*0.7))
	strokeRect(ops, area, tint)
})

var Restore = custom(func(ops *op.Ops, scale float32, tint color.NRGBA) {
	back := image.Rect(int(scale*0.38), int(scale*0.26), int(scale*0.74), int(scale*0.62))
	front := image.Rect(int(scale*0.26), int(scale*0.38), int(scale*0.62), int(scale*0.74))
	paint.FillShape(ops, tint, clip.Rect{Min: back.Min, Max: image.Pt(back.Max.X, back.Min.Y+1)}.Op())
	paint.FillShape(ops, tint, clip.Rect{Min: image.Pt(back.Max.X-1, back.Min.Y), Max: image.Pt(back.Max.X, back.Max.Y)}.Op())
	strokeRect(ops, front, tint)
})

var WindowClose = custom(func(ops *op.Ops, scale float32, tint color.NRGBA) {
	var outline clip.Path
	outline.Begin(ops)
	outline.MoveTo(f32.Pt(scale*0.3, scale*0.3))
	outline.LineTo(f32.Pt(scale*0.7, scale*0.7))
	outline.MoveTo(f32.Pt(scale*0.7, scale*0.3))
	outline.LineTo(f32.Pt(scale*0.3, scale*0.7))
	paint.FillShape(ops, tint, clip.Stroke{Path: outline.End(), Width: 1}.Op())
})

func strokeRect(ops *op.Ops, area image.Rectangle, tint color.NRGBA) {
	paint.FillShape(ops, tint, clip.Rect{Min: area.Min, Max: image.Pt(area.Max.X, area.Min.Y+1)}.Op())
	paint.FillShape(ops, tint, clip.Rect{Min: image.Pt(area.Min.X, area.Max.Y-1), Max: area.Max}.Op())
	paint.FillShape(ops, tint, clip.Rect{Min: area.Min, Max: image.Pt(area.Min.X+1, area.Max.Y)}.Op())
	paint.FillShape(ops, tint, clip.Rect{Min: image.Pt(area.Max.X-1, area.Min.Y), Max: area.Max}.Op())
}

var MoreH = custom(func(ops *op.Ops, scale float32, tint color.NRGBA) {
	distance := max(int(scale*0.16+0.5), 3)
	gap := max(int(scale*0.12+0.5), 2)
	x := (int(scale) - 3*distance - 2*gap) / 2
	y := (int(scale) - distance) / 2

	for index := 0; index < 3; index++ {
		area := image.Rect(x, y, x+distance, y+distance)
		paint.FillShape(ops, tint, clip.Ellipse(area).Op(ops))
		x += distance + gap
	}
})
