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

func (photo *Photo) Layout(gtx layout.Context, picture []byte, seed string, size int) layout.Dimensions {
	photo.decode(picture)

	if !photo.valid {
		return Layout(gtx, seed, size)
	}

	ops := gtx.Ops
	mask := clip.Ellipse(image.Rectangle{Max: image.Pt(size, size)}).Push(ops)
	side := float32(min(photo.bounds.X, photo.bounds.Y))
	scale := float32(size) / side
	offset := f32.Pt(-float32(photo.bounds.X-int(side))/2, -float32(photo.bounds.Y-int(side))/2)
	transform := op.Affine(f32.Affine2D{}.Offset(offset).Scale(f32.Point{}, f32.Pt(scale, scale))).Push(ops)
	photo.image.Filter = paint.FilterLinear
	photo.image.Add(ops)
	paint.PaintOp{}.Add(ops)
	transform.Pop()
	mask.Pop()

	return layout.Dimensions{Size: image.Pt(size, size)}
}

func (photo *Photo) decode(picture []byte) {
	if bytes.Equal(picture, photo.source) {
		return
	}

	photo.source = bytes.Clone(picture)
	photo.valid = false

	if len(picture) == 0 {
		return
	}

	decoded, _, err := image.Decode(bytes.NewReader(picture))

	if err != nil {
		return
	}

	photo.image = paint.NewImageOp(decoded)
	photo.bounds = decoded.Bounds().Size()
	photo.valid = photo.bounds.X > 0 && photo.bounds.Y > 0
}
