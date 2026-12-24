package glyphs

import (
	"image"
	"image/color"
	"math"
	"sort"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

const (
	foregroundIndex = 0xffff
	maxPaintDepth   = 32
	emojiScale      = 0.95
)

type colorFn func(x, y float32) color.NRGBA

type painter struct {
	face  *face
	dst   *image.RGBA
	depth int
}

func (cache *Cache) renderColor(face *face, gid font.GID, paint tables.PaintTable, span float32) *Glyph {
	ext, _ := face.FontHExtents()
	emH := float32(ext.Ascender - ext.Descender)

	if emH <= 0 {
		emH = face.upem
	}

	cellH := float32(cache.metrics.CellH)
	scale := cellH * emojiScale / emH
	adv := face.HorizontalAdvance(gid) * scale

	if adv > span && adv > 0 {
		scale *= span / adv
		adv = span
	}

	top := (cellH - emH*scale) / 2
	baseline := top + float32(ext.Ascender)*scale

	matrix := identity().translate((span-adv)/2, baseline).mul(affine{a: scale, d: -scale})

	width := int(math.Ceil(float64(span))) + 2
	height := cache.metrics.CellH + 2
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	brush := &painter{face: face, dst: dst}
	brush.paint(paint, matrix.translate(0, 0), rgba(0xff, 0xff, 0xff, 0xff))

	return &Glyph{Color: dst, Off: image.Point{}}
}

func (painter *painter) paletteColor(idx uint16, alpha tables.Fixed214, fg color.NRGBA) color.NRGBA {
	tint := fg

	if idx != foregroundIndex && len(painter.face.CPAL) > 0 && int(idx) < len(painter.face.CPAL[0]) {
		rec := painter.face.CPAL[0][idx]
		tint = rgba(rec.Red, rec.Green, rec.Blue, rec.Alpha)
	}

	tint.A = uint8(float32(tint.A) * f214(alpha))
	return tint
}

func f214(coord tables.Fixed214) float32 {
	return float32(coord) / (1 << 14)
}

func (painter *painter) paint(table tables.PaintTable, matrix affine, fg color.NRGBA) {
	if painter.depth > maxPaintDepth || table == nil {
		return
	}

	painter.depth++
	defer func() { painter.depth-- }()

	switch value := table.(type) {
	case tables.PaintColrLayersResolved:
		for _, layer := range value {
			col := painter.paletteColor(layer.PaletteIndex, 1<<14, fg)
			painter.fillGlyph(font.GID(layer.GlyphID), matrix, func(float32, float32) color.NRGBA { return col })
		}
	case tables.PaintColrLayers:
		layers, err := painter.face.COLR.LayerList.Resolve(value)

		if err != nil {
			return
		}

		for _, table := range layers {
			painter.paint(table, matrix, fg)
		}
	case tables.PaintGlyph:
		src := painter.source(value.Paint, matrix, fg)
		painter.fillGlyph(font.GID(value.GlyphID), matrix, src)
	case tables.PaintColrGlyph:
		if sub, ok := painter.face.COLR.Search(tables.GlyphID(value.GlyphID)); ok {
			painter.paint(sub, matrix, fg)
		}
	case tables.PaintComposite:
		painter.paint(value.BackdropPaint, matrix, fg)
		painter.paint(value.SourcePaint, matrix, fg)
	default:
		if child, inner, ok := transformOf(table); ok {
			painter.paint(child, matrix.mul(inner), fg)
		}
	}
}

func (painter *painter) source(table tables.PaintTable, matrix affine, fg color.NRGBA) colorFn {
	solid := func(tint color.NRGBA) colorFn {
		return func(float32, float32) color.NRGBA { return tint }
	}

	switch value := table.(type) {
	case tables.PaintSolid:
		return solid(painter.paletteColor(value.PaletteIndex, value.Alpha, fg))
	case tables.PaintVarSolid:
		return solid(painter.paletteColor(value.PaletteIndex, value.Alpha, fg))
	case tables.PaintLinearGradient:
		return painter.linear(value.ColorLine, value.X0, value.Y0, value.X1, value.Y1, matrix, fg)
	case tables.PaintVarLinearGradient:
		return painter.linear(varLine(value.ColorLine), value.X0, value.Y0, value.X1, value.Y1, matrix, fg)
	case tables.PaintRadialGradient:
		return painter.radial(value.ColorLine, value.X1, value.Y1, value.Radius1, matrix, fg)
	case tables.PaintVarRadialGradient:
		return painter.radial(varLine(value.ColorLine), value.X1, value.Y1, value.Radius1, matrix, fg)
	case tables.PaintSweepGradient:
		return painter.stopsAt(value.ColorLine, fg, 0.5)
	}

	if child, inner, ok := transformOf(table); ok {
		return painter.source(child, matrix.mul(inner), fg)
	}

	return solid(fg)
}

func varLine(varColorLine tables.VarColorLine) tables.ColorLine {
	out := tables.ColorLine{Extend: varColorLine.Extend, ColorStops: make([]tables.ColorStop, len(varColorLine.ColorStops))}

	for index, varColorStop := range varColorLine.ColorStops {
		out.ColorStops[index] = tables.ColorStop{StopOffset: varColorStop.StopOffset, PaletteIndex: varColorStop.PaletteIndex, Alpha: varColorStop.Alpha}
	}

	return out
}

func (painter *painter) colorAt(line tables.ColorLine, progress float32, fg color.NRGBA) color.NRGBA {
	stops := line.ColorStops

	if len(stops) == 0 {
		return fg
	}

	sort.SliceStable(stops, func(index, next int) bool { return stops[index].StopOffset < stops[next].StopOffset })
	progress = min(max(progress, 0), 1)

	first := stops[0]

	if progress <= f214(first.StopOffset) {
		return painter.paletteColor(first.PaletteIndex, first.Alpha, fg)
	}

	for index := 1; index < len(stops); index++ {
		first, second := stops[index-1], stops[index]
		ta, tb := f214(first.StopOffset), f214(second.StopOffset)

		if progress > tb {
			continue
		}

		ca := painter.paletteColor(first.PaletteIndex, first.Alpha, fg)
		cb := painter.paletteColor(second.PaletteIndex, second.Alpha, fg)
		factor := float32(0)

		if tb > ta {
			factor = (progress - ta) / (tb - ta)
		}

		return lerp(ca, cb, factor)
	}

	last := stops[len(stops)-1]
	return painter.paletteColor(last.PaletteIndex, last.Alpha, fg)
}

func (painter *painter) stopsAt(line tables.ColorLine, fg color.NRGBA, progress float32) colorFn {
	tint := painter.colorAt(line, progress, fg)
	return func(float32, float32) color.NRGBA { return tint }
}

func (painter *painter) linear(line tables.ColorLine, x0, y0, x1, y1 int16, matrix affine, fg color.NRGBA) colorFn {
	inv := matrix.invert()
	ax, ay := float32(x0), float32(y0)
	dx, dy := float32(x1)-ax, float32(y1)-ay
	den := dx*dx + dy*dy

	if den == 0 {
		return painter.stopsAt(line, fg, 0)
	}

	return func(px, py float32) color.NRGBA {
		x, y := inv.apply(px, py)
		progress := ((x-ax)*dx + (y-ay)*dy) / den
		return painter.colorAt(line, progress, fg)
	}
}

func (painter *painter) radial(line tables.ColorLine, cx, cy int16, row uint16, matrix affine, fg color.NRGBA) colorFn {
	inv := matrix.invert()

	if row == 0 {
		return painter.stopsAt(line, fg, 1)
	}

	return func(px, py float32) color.NRGBA {
		x, y := inv.apply(px, py)
		dx, dy := x-float32(cx), y-float32(cy)
		progress := float32(math.Sqrt(float64(dx*dx+dy*dy))) / float32(row)
		return painter.colorAt(line, progress, fg)
	}
}

func (painter *painter) fillGlyph(gid font.GID, matrix affine, src colorFn) {
	outline, ok := painter.face.GlyphDataOutline(gid)

	if !ok {
		return
	}

	mask, off := rasterize([]ot.Segment(outline.Segments), matrix)

	if mask == nil {
		return
	}

	area := painter.dst.Bounds()
	mw, mh := mask.Rect.Dx(), mask.Rect.Dy()

	for y := 0; y < mh; y++ {
		dy := off.Y + y

		if dy < area.Min.Y || dy >= area.Max.Y {
			continue
		}

		for x := 0; x < mw; x++ {
			cov := mask.Pix[y*mask.Stride+x]

			if cov == 0 {
				continue
			}

			dx := off.X + x

			if dx < area.Min.X || dx >= area.Max.X {
				continue
			}

			tint := src(float32(dx)+0.5, float32(dy)+0.5)
			start := uint32(tint.A) * uint32(cov) / 255
			blendPremul(painter.dst, dx, dy, tint, start)
		}
	}
}

func blendPremul(dst *image.RGBA, x, y int, tint color.NRGBA, start uint32) {
	if start == 0 {
		return
	}

	index := dst.PixOffset(x, y)
	pix := dst.Pix[index : index+4 : index+4]
	ia := 255 - start
	pix[0] = uint8((uint32(tint.R)*start + uint32(pix[0])*ia) / 255)
	pix[1] = uint8((uint32(tint.G)*start + uint32(pix[1])*ia) / 255)
	pix[2] = uint8((uint32(tint.B)*start + uint32(pix[2])*ia) / 255)
	pix[3] = uint8(start + uint32(pix[3])*ia/255)
}

func lerp(first, second color.NRGBA, factor float32) color.NRGBA {
	blend := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*factor) }
	return color.NRGBA{R: blend(first.R, second.R), G: blend(first.G, second.G), B: blend(first.B, second.B), A: blend(first.A, second.A)}
}

func transformOf(table tables.PaintTable) (tables.PaintTable, affine, bool) {
	around := func(cx, cy int16, matrix affine) affine {
		x, y := float32(cx), float32(cy)
		return identity().translate(x, y).mul(matrix).translate(-x, -y)
	}
	rot := func(angle tables.Fixed214) affine {
		radius := float64(f214(angle)) * math.Pi
		scale, center := float32(math.Sin(radius)), float32(math.Cos(radius))
		return affine{a: center, b: scale, c: -scale, d: center}
	}
	skew := func(ax, ay tables.Fixed214) affine {
		tx := float32(math.Tan(float64(f214(ax)) * math.Pi))
		ty := float32(math.Tan(float64(f214(ay)) * math.Pi))
		return affine{a: 1, b: ty, c: -tx, d: 1}
	}

	switch value := table.(type) {
	case tables.PaintTransform:
		tr := value.Transform
		return value.Paint, affine{a: tr.Xx, b: tr.Yx, c: tr.Xy, d: tr.Yy, e: tr.Dx, f: tr.Dy}, true
	case tables.PaintVarTransform:
		tr := value.Transform
		return value.Paint, affine{a: tr.Xx, b: tr.Yx, c: tr.Xy, d: tr.Yy, e: tr.Dx, f: tr.Dy}, true
	case tables.PaintTranslate:
		return value.Paint, identity().translate(float32(value.Dx), float32(value.Dy)), true
	case tables.PaintVarTranslate:
		return value.Paint, identity().translate(float32(value.Dx), float32(value.Dy)), true
	case tables.PaintScale:
		return value.Paint, affine{a: f214(value.ScaleX), d: f214(value.ScaleY)}, true
	case tables.PaintVarScale:
		return value.Paint, affine{a: f214(value.ScaleX), d: f214(value.ScaleY)}, true
	case tables.PaintScaleAroundCenter:
		return value.Paint, around(value.CenterX, value.CenterY, affine{a: f214(value.ScaleX), d: f214(value.ScaleY)}), true
	case tables.PaintVarScaleAroundCenter:
		return value.Paint, around(value.CenterX, value.CenterY, affine{a: f214(value.ScaleX), d: f214(value.ScaleY)}), true
	case tables.PaintScaleUniform:
		return value.Paint, affine{a: f214(value.Scale), d: f214(value.Scale)}, true
	case tables.PaintVarScaleUniform:
		return value.Paint, affine{a: f214(value.Scale), d: f214(value.Scale)}, true
	case tables.PaintScaleUniformAroundCenter:
		return value.Paint, around(value.CenterX, value.CenterY, affine{a: f214(value.Scale), d: f214(value.Scale)}), true
	case tables.PaintVarScaleUniformAroundCenter:
		return value.Paint, around(value.CenterX, value.CenterY, affine{a: f214(value.Scale), d: f214(value.Scale)}), true
	case tables.PaintRotate:
		return value.Paint, rot(value.Angle), true
	case tables.PaintVarRotate:
		return value.Paint, rot(value.Angle), true
	case tables.PaintRotateAroundCenter:
		return value.Paint, around(value.CenterX, value.CenterY, rot(value.Angle)), true
	case tables.PaintVarRotateAroundCenter:
		return value.Paint, around(value.CenterX, value.CenterY, rot(value.Angle)), true
	case tables.PaintSkew:
		return value.Paint, skew(value.XSkewAngle, value.YSkewAngle), true
	case tables.PaintVarSkew:
		return value.Paint, skew(value.XSkewAngle, value.YSkewAngle), true
	case tables.PaintSkewAroundCenter:
		return value.Paint, around(value.CenterX, value.CenterY, skew(value.XSkewAngle, value.YSkewAngle)), true
	case tables.PaintVarSkewAroundCenter:
		return value.Paint, around(value.CenterX, value.CenterY, skew(value.XSkewAngle, value.YSkewAngle)), true
	}

	return nil, affine{}, false
}
