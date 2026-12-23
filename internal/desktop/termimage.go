package desktop

import (
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

type termImage struct {
	path   string
	loaded bool
	size   image.Point
	op     paint.ImageOp
}

func (a *App) loadTermImage() {
	path := a.settings.TermImage

	if path == a.termImage.path {
		return
	}

	a.termImage = termImage{path: path}

	if path == "" {
		return
	}

	file, err := os.Open(path)

	if err != nil {
		a.toasts.Error("Couldn't open the background image", err.Error())
		return
	}

	defer file.Close()

	decoded, _, err := image.Decode(file)

	if err != nil {
		a.toasts.Error("Couldn't read the background image", err.Error())
		return
	}

	a.termImage.op = paint.NewImageOp(decoded)
	a.termImage.size = decoded.Bounds().Size()
	a.termImage.loaded = true
}

func (a *App) paintTermImage(gtx C, area image.Point, lift int) {
	picture := a.termImage

	if !picture.loaded || picture.size.X == 0 || picture.size.Y == 0 {
		return
	}

	canvas := image.Pt(area.X, area.Y+lift)
	scale := max(float32(canvas.X)/float32(picture.size.X), float32(canvas.Y)/float32(picture.size.Y))
	offset := f32.Pt((float32(canvas.X)-float32(picture.size.X)*scale)/2, (float32(canvas.Y)-float32(picture.size.Y)*scale)/2-float32(lift))

	defer clip.Rect{Min: image.Pt(0, -lift), Max: area}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, percent(a.settings.TermImageOpacity)).Pop()
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(offset)).Push(gtx.Ops).Pop()
	picture.op.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}
