package settings

import (
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	imageThumbWidth  = unit.Dp(240)
	imageThumbHeight = unit.Dp(135)
	imageThumbPixels = 480
	imageThumbScale  = 0.92
	imageThumbRise   = unit.Dp(10)
	imageThumbBorder = unit.Dp(1)
)

type imageThumb struct {
	path    string
	ready   bool
	size    image.Point
	op      paint.ImageOp
	decoded chan decodedThumb
	appear  kit.Anim
}

type decodedThumb struct {
	path    string
	picture image.Image
}

func (dialog *Dialog) updateImageThumb(app base.Host) {
	thumb := &dialog.image.thumb

	if thumb.decoded == nil {
		thumb.decoded = make(chan decodedThumb, 1)
	}

	select {
	case result := <-thumb.decoded:
		if result.path == dialog.image.path && result.picture != nil {
			thumb.op = paint.NewImageOp(result.picture)
			thumb.size = result.picture.Bounds().Size()
			thumb.ready = true
			thumb.appear.Set(0)
		}
	default:
	}

	if thumb.path == dialog.image.path {
		return
	}

	thumb.path, thumb.ready = dialog.image.path, false

	if thumb.path == "" {
		return
	}

	go func(path string) {
		thumb.decoded <- decodedThumb{path: path, picture: shrink(decodeFile(path), imageThumbPixels)}
		app.Invalidate()
	}(thumb.path)
}

func (thumb *imageThumb) paintCover(gtx Context, box image.Rectangle) {
	cover := max(float32(box.Dx())/float32(thumb.size.X), float32(box.Dy())/float32(thumb.size.Y))
	offset := f32.Pt(float32(box.Min.X)+(float32(box.Dx())-float32(thumb.size.X)*cover)/2, float32(box.Min.Y)+(float32(box.Dy())-float32(thumb.size.Y)*cover)/2)
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(cover, cover)).Offset(offset)).Push(gtx.Ops).Pop()
	thumb.op.Filter = paint.FilterLinear
	thumb.op.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func decodeFile(path string) image.Image {
	file, err := os.Open(path)

	if err != nil {
		return nil
	}

	defer file.Close()
	picture, _, err := image.Decode(file)

	if err != nil {
		return nil
	}

	return picture
}

func shrink(picture image.Image, longest int) image.Image {
	if picture == nil {
		return nil
	}

	bounds := picture.Bounds()
	step := max((max(bounds.Dx(), bounds.Dy())+longest-1)/longest, 1)
	small := image.NewNRGBA(image.Rect(0, 0, bounds.Dx()/step, bounds.Dy()/step))

	for y := 0; y < small.Bounds().Dy(); y++ {
		for x := 0; x < small.Bounds().Dx(); x++ {
			small.Set(x, y, color.NRGBAModel.Convert(picture.At(bounds.Min.X+x*step, bounds.Min.Y+y*step)))
		}
	}

	return small
}

func (dialog *Dialog) imageThumbView(page page) func(gtx Context) Dimensions {
	return page.block(func(gtx Context) Dimensions {
		thumb := &dialog.image.thumb
		ui := page.ui
		size := image.Pt(gtx.Dp(imageThumbWidth), gtx.Dp(imageThumbHeight))

		if !thumb.ready || thumb.size.X == 0 || thumb.size.Y == 0 {
			kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(ui.Th.Radius), ui.Th.Field)
			return Dimensions{Size: size}
		}

		shown := thumb.appear.Animate(gtx, 1, kit.Slow)
		scale := imageThumbScale + (1-imageThumbScale)*shown
		rise := float32(gtx.Dp(imageThumbRise)) * (1 - shown)
		center := f32.Pt(float32(size.X)/2, float32(size.Y)/2)

		motion := op.Affine(f32.AffineId().Scale(center, f32.Pt(scale, scale)).Offset(f32.Pt(0, rise))).Push(gtx.Ops)
		fade := paint.PushOpacity(gtx.Ops, shown)
		radius := gtx.Dp(ui.Th.Radius)
		frame := clip.UniformRRect(image.Rectangle{Max: size}, radius).Push(gtx.Ops)

		thumb.paintCover(gtx, image.Rectangle{Max: size})

		frame.Pop()
		kit.Border(gtx, image.Rectangle{Max: size}, radius, float32(gtx.Dp(imageThumbBorder)), ui.Th.FieldLine)
		fade.Pop()
		motion.Pop()

		return Dimensions{Size: size}
	})
}
