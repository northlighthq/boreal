package glyphs

import (
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/vector"
)

type Glyph struct {
	Mask  *image.Alpha
	Color *image.RGBA
	Off   image.Point
}

func (glyph *Glyph) Empty() bool {
	return glyph == nil || (glyph.Mask == nil && glyph.Color == nil)
}

const (
	maxGlyphs    = 8192
	maxLigatures = 4096
)

type Metrics struct {
	CellW, CellH int
	Baseline     int
}

type glyphKey struct {
	letter rune
	style  Style
	cells  uint8
}

type Cache struct {
	set     *Set
	px      float32
	line    float32
	metrics Metrics

	mu     sync.Mutex
	glyphs map[glyphKey]*Glyph
	byGID  map[gidKey]*Glyph

	ligMu   sync.Mutex
	ligs    [4]map[string][]font.GID
	pattern []rune
	ligText []byte
	shaper  shaping.HarfbuzzShaper
}

func NewCache(set *Set, px, lineHeight float32) *Cache {
	cache := &Cache{set: set, px: px, line: lineHeight, glyphs: map[glyphKey]*Glyph{}, byGID: map[gidKey]*Glyph{}}

	primary := set.styles[Regular]
	scale := px / primary.upem
	ext, _ := primary.FontHExtents()
	asc := float32(ext.Ascender) * scale
	desc := -float32(ext.Descender) * scale

	gid, _ := primary.NominalGlyph('M')
	adv := primary.HorizontalAdvance(gid) * scale

	glyphH := asc + desc
	height := int(math.Round(float64(glyphH * lineHeight)))
	cache.metrics = Metrics{
		CellW:    max(int(math.Round(float64(adv))), 1),
		CellH:    max(height, 1),
		Baseline: int(math.Round(float64((float32(height)-glyphH)/2 + asc))),
	}
	return cache
}

func (cache *Cache) Metrics() Metrics {
	return cache.metrics
}

func (cache *Cache) Get(letter rune, style Style, cells int) *Glyph {
	key := glyphKey{letter, style, uint8(cells)}

	cache.mu.Lock()
	glyph, ok := cache.glyphs[key]
	cache.mu.Unlock()

	if ok {
		return glyph
	}

	glyph = cache.render(letter, style, cells)

	cache.mu.Lock()

	if len(cache.glyphs) >= maxGlyphs {
		clear(cache.glyphs)
	}

	cache.glyphs[key] = glyph
	cache.mu.Unlock()
	return glyph
}

func (cache *Cache) render(letter rune, style Style, cells int) *Glyph {
	face, gid := cache.set.find(letter, style, cells == 2 && letter >= 0x2190)
	return cache.renderFace(face, gid, style, cells)
}

func (cache *Cache) renderFace(face *face, gid font.GID, style Style, cells int) *Glyph {
	span := float32(cells * cache.metrics.CellW)

	if paint, ok := face.GlyphDataColor(gid); ok && face.CPAL != nil {
		return cache.renderColor(face, gid, paint.Paint, span)
	}

	outline, ok := face.GlyphDataOutline(gid)

	if !ok || len(outline.Segments) == 0 {
		return &Glyph{}
	}

	scale := cache.px / face.upem
	adv := face.HorizontalAdvance(gid) * scale

	if adv > span*1.05 && adv > 0 {
		scale *= span / adv
		adv = span
	}

	matrix := identity()
	matrix = matrix.translate((span-adv)/2, float32(cache.metrics.Baseline)).mul(affine{a: scale, d: -scale})

	mask, off := rasterize([]ot.Segment(outline.Segments), matrix)

	if mask == nil {
		return &Glyph{}
	}

	if (style == Bold || style == BoldItalic) && face != cache.set.styles[Bold] && face != cache.set.styles[BoldItalic] {
		embolden(mask)
	}

	return &Glyph{Mask: mask, Off: off}
}

func rasterize(segs []ot.Segment, matrix affine) (*image.Alpha, image.Point) {
	minX, minY := float32(math.MaxFloat32), float32(math.MaxFloat32)
	maxX, maxY := float32(-math.MaxFloat32), float32(-math.MaxFloat32)

	for _, segment := range segs {
		for _, segmentPoint := range segment.ArgsSlice() {
			x, y := matrix.apply(segmentPoint.X, segmentPoint.Y)
			minX, minY = min(minX, x), min(minY, y)
			maxX, maxY = max(maxX, x), max(maxY, y)
		}
	}

	if minX > maxX {
		return nil, image.Point{}
	}

	x0, y0 := int(math.Floor(float64(minX)))-1, int(math.Floor(float64(minY)))-1
	x1, y1 := int(math.Ceil(float64(maxX)))+1, int(math.Ceil(float64(maxY)))+1
	width, height := x1-x0, y1-y0

	if width <= 0 || height <= 0 || width > 4096 || height > 4096 {
		return nil, image.Point{}
	}

	rasterizer := vector.NewRasterizer(width, height)
	fx, fy := float32(x0), float32(y0)
	pt := func(segmentPoint ot.SegmentPoint) (float32, float32) {
		x, y := matrix.apply(segmentPoint.X, segmentPoint.Y)
		return x - fx, y - fy
	}

	for _, segment := range segs {
		switch segment.Op {
		case ot.SegmentOpMoveTo:
			rasterizer.ClosePath()
			rasterizer.MoveTo(pt(segment.Args[0]))
		case ot.SegmentOpLineTo:
			rasterizer.LineTo(pt(segment.Args[0]))
		case ot.SegmentOpQuadTo:
			ax, ay := pt(segment.Args[0])
			bx, by := pt(segment.Args[1])
			rasterizer.QuadTo(ax, ay, bx, by)
		case ot.SegmentOpCubeTo:
			ax, ay := pt(segment.Args[0])
			bx, by := pt(segment.Args[1])
			cx, cy := pt(segment.Args[2])
			rasterizer.CubeTo(ax, ay, bx, by, cx, cy)
		}
	}

	rasterizer.ClosePath()

	mask := image.NewAlpha(image.Rect(0, 0, width, height))
	rasterizer.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	return mask, image.Pt(x0, y0)
}

func embolden(alpha *image.Alpha) {
	width := alpha.Rect.Dx()

	for y := 0; y < alpha.Rect.Dy(); y++ {
		row := alpha.Pix[y*alpha.Stride : y*alpha.Stride+width]

		for x := width - 1; x > 0; x-- {
			row[x] = max(row[x], row[x-1])
		}
	}
}

type affine struct {
	a, b, c, d, e, f float32
}

func identity() affine {
	return affine{a: 1, d: 1}
}

func (matrix affine) apply(x, y float32) (float32, float32) {
	return matrix.a*x + matrix.c*y + matrix.e, matrix.b*x + matrix.d*y + matrix.f
}

func (matrix affine) mul(other affine) affine {
	return affine{
		a: matrix.a*other.a + matrix.c*other.b,
		b: matrix.b*other.a + matrix.d*other.b,
		c: matrix.a*other.c + matrix.c*other.d,
		d: matrix.b*other.c + matrix.d*other.d,
		e: matrix.a*other.e + matrix.c*other.f + matrix.e,
		f: matrix.b*other.e + matrix.d*other.f + matrix.f,
	}
}

func (matrix affine) translate(x, y float32) affine {
	return matrix.mul(affine{a: 1, d: 1, e: x, f: y})
}

func (matrix affine) invert() affine {
	det := matrix.a*matrix.d - matrix.b*matrix.c

	if det == 0 {
		return identity()
	}

	inv := 1 / det
	return affine{
		a: matrix.d * inv,
		b: -matrix.b * inv,
		c: -matrix.c * inv,
		d: matrix.a * inv,
		e: (matrix.c*matrix.f - matrix.d*matrix.e) * inv,
		f: (matrix.b*matrix.e - matrix.a*matrix.f) * inv,
	}
}

func rgba(red, green, second, first uint8) color.NRGBA {
	return color.NRGBA{R: red, G: green, B: second, A: first}
}
