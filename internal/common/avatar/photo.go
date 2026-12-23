package avatar

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

type Photo struct {
	source []byte
	image  paint.ImageOp
	bounds image.Point
	valid  bool
}

func (p *Photo) Layout(gtx layout.Context, picture []byte, seed string, size int) layout.Dimensions {
	p.decode(picture)

	if !p.valid {
		return Layout(gtx, seed, size)
	}

	ops := gtx.Ops
	mask := clip.Ellipse(image.Rectangle{Max: image.Pt(size, size)}).Push(ops)
	side := float32(min(p.bounds.X, p.bounds.Y))
	scale := float32(size) / side
	offset := f32.Pt(-float32(p.bounds.X-int(side))/2, -float32(p.bounds.Y-int(side))/2)
	transform := op.Affine(f32.Affine2D{}.Offset(offset).Scale(f32.Point{}, f32.Pt(scale, scale))).Push(ops)
	p.image.Filter = paint.FilterLinear
	p.image.Add(ops)
	paint.PaintOp{}.Add(ops)
	transform.Pop()
	mask.Pop()

	return layout.Dimensions{Size: image.Pt(size, size)}
}

func (p *Photo) decode(picture []byte) {
	if bytes.Equal(picture, p.source) {
		return
	}

	p.source = bytes.Clone(picture)
	p.valid = false

	if len(picture) == 0 {
		return
	}

	decoded, _, err := image.Decode(bytes.NewReader(picture))

	if err != nil {
		return
	}

	p.image = paint.NewImageOp(decoded)
	p.bounds = decoded.Bounds().Size()
	p.valid = p.bounds.X > 0 && p.bounds.Y > 0
}
