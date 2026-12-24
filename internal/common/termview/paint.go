package termview

import (
	"fmt"
	"image"
	"image/color"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"github.com/northlighthq/glyphs"
	"github.com/northlighthq/vt"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
)

const (
	cursorBarWidth   = 2
	cursorLineHeight = 2
	scrollbarWidth   = 4
	faintAlpha       = 0x99
	inkSlack         = 2
)

type filler func(area image.Rectangle, tint color.NRGBA)

type rowEntry struct {
	cells []vt.Cell
	hash  uint64
	img   *image.RGBA
	pix   []byte
	op    paint.ImageOp
	valid bool
}

func (entry *rowEntry) canvas(width, height int) {
	if width <= 0 {
		entry.img = nil
		return
	}

	need := width * height * 4

	if cap(entry.pix) < need {
		entry.pix = make([]byte, need)
	} else {
		entry.pix = entry.pix[:need]
		clear(entry.pix)
	}

	entry.img = &image.RGBA{Pix: entry.pix, Stride: width * 4, Rect: image.Rect(0, 0, width, height)}
}

type rowCache struct {
	rows  []rowEntry
	size  image.Point
	stale bool
	dirty []int
	pool  []rowEntry
	taken []bool
}

func (cache *rowCache) invalidate() {
	cache.rows = nil
	cache.stale = true
}

func hashCells(cells []vt.Cell) uint64 {
	height := uint64(14695981039346656037)

	for _, cell := range cells {
		height = (height ^ (uint64(uint32(cell.Rune)) | uint64(cell.Fg)<<32)) * 1099511628211
		height = (height ^ (uint64(cell.Bg) | uint64(cell.Attr)<<32 | uint64(cell.Link)<<48)) * 1099511628211
	}

	return height
}

func (view *View) paintRows(gtx layout.Context, fresh bool) {
	frame := &view.frame
	cache := &view.cache
	rowSize := image.Pt(frame.Cols*view.metrics.width, view.metrics.height)

	if len(cache.rows) != frame.Rows || cache.size != rowSize {
		cache.rows = make([]rowEntry, frame.Rows)
		cache.size = rowSize
		cache.stale = true
	}

	if fresh || cache.stale {
		view.updateRows()
		cache.stale = false
	}

	for y := range cache.rows {
		if cache.rows[y].img == nil {
			continue
		}

		off := op.Offset(image.Pt(0, y*rowSize.Y)).Push(gtx.Ops)
		area := clip.Rect{Max: cache.rows[y].img.Rect.Size()}.Push(gtx.Ops)
		cache.rows[y].op.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		area.Pop()
		off.Pop()
	}
}

func (view *View) updateRows() {
	frame := &view.frame
	cache := &view.cache

	if frame.AltScreen != view.hlAlt {
		view.hlAlt = frame.AltScreen
		cache.invalidate()
	}

	cache.dirty = cache.dirty[:0]
	cache.pool = cache.pool[:0]

	for y := range cache.rows {
		entry := &cache.rows[y]

		if !entry.valid || !slices.Equal(entry.cells, frame.Row(y)) {
			cache.dirty = append(cache.dirty, y)
			cache.pool = append(cache.pool, *entry)
		}
	}

	if len(cache.dirty) == 0 {
		return
	}

	cache.taken = slices.Grow(cache.taken[:0], len(cache.pool))[:len(cache.pool)]
	clear(cache.taken)
	todo := cache.dirty[:0]

	for _, y := range cache.dirty {
		cells := frame.Row(y)
		height := hashCells(cells)
		found := -1

		for index, entry := range cache.pool {
			if !cache.taken[index] && entry.valid && entry.hash == height && slices.Equal(entry.cells, cells) {
				found = index
				break
			}
		}

		if found < 0 {
			todo = append(todo, y)
			continue
		}

		cache.taken[found] = true
		cache.rows[y] = cache.pool[found]
	}

	next := 0

	for _, y := range todo {
		for cache.taken[next] {
			next++
		}

		entry := cache.pool[next]
		cache.taken[next] = true
		cells := frame.Row(y)

		view.rasterRow(&entry, cells)
		entry.cells = append(entry.cells[:0], cells...)
		entry.hash = hashCells(cells)
		entry.valid = true

		if entry.img != nil {
			entry.op = paint.NewImageOp(entry.img)
			entry.op.Filter = paint.FilterNearest
		}

		cache.rows[y] = entry
	}

	clear(cache.pool)
}

func (view *View) rasterRow(entry *rowEntry, cells []vt.Cell) {
	cells = view.highlight(cells)
	entry.canvas(view.inkWidth(cells), view.metrics.height)

	if entry.img != nil {
		view.paintRow(entry.img, cells)
	}
}

func (view *View) paintRow(img *image.RGBA, cells []vt.Cell) {
	origin := img.Rect.Min
	fill := func(area image.Rectangle, tint color.NRGBA) { fillImage(img, area.Add(origin), tint) }

	for x := 0; x < len(cells); {
		_, bg := view.colors(cells[x])
		start := x

		for x < len(cells) {
			if _, bc := view.colors(cells[x]); bc != bg {
				break
			}

			x++
		}

		if bg != view.theme.Background {
			fill(image.Rect(start*view.metrics.width, 0, x*view.metrics.width, view.metrics.height), bg)
		}
	}

	ligs := view.ligatures(cells)

	for x, cell := range cells {
		if cell.Width() == 0 || cell.Rune == 0 || cell.Rune == ' ' {
			continue
		}

		fg, _ := view.colors(cell)

		if isBoxRune(cell.Rune) {
			view.drawBox(fill, cell.Rune, x*view.metrics.width, fg)
			continue
		}

		glyph := view.glyphs.Get(cell.Rune, cellStyle(cell), int(cell.Width()))

		if ligs != nil && ligs[x] != 0 {
			glyph = view.glyphs.GetGlyph(ligs[x], cellStyle(cell))
		}

		blitGlyph(img, glyph, origin.Add(image.Pt(x*view.metrics.width, 0)), fg)
	}

	view.paintDecorations(fill, cells)
}

func (view *View) inkWidth(cells []vt.Cell) int {
	last := -1

	for index, cell := range cells {
		if (cell.Rune != 0 && cell.Rune != ' ') || cell.Style() != 0 || cell.Bg != vt.DefaultColor || cell.Link != 0 {
			last = index
		}
	}

	if last < 0 {
		return 0
	}

	return min(last+1+inkSlack, len(cells)) * view.metrics.width
}

func cellStyle(cell vt.Cell) glyphs.Style {
	bold := cell.Attr&vt.AttrBold != 0
	italic := cell.Attr&vt.AttrItalic != 0

	switch {
	case bold && italic:
		return glyphs.BoldItalic
	case bold:
		return glyphs.Bold
	case italic:
		return glyphs.Italic
	}

	return glyphs.Regular
}

func blitGlyph(canvas *image.RGBA, glyph *glyphs.Glyph, origin image.Point, ink color.NRGBA) {
	switch {
	case glyph.Empty():
	case glyph.Color != nil:
		blitColor(canvas, glyph.Color, origin.Add(glyph.Off))
	default:
		blitMask(canvas, glyph.Mask, origin.Add(glyph.Off), ink)
	}
}

func blitColor(canvas, source *image.RGBA, at image.Point) {
	area := source.Rect.Sub(source.Rect.Min).Add(at).Intersect(canvas.Rect)

	for y := area.Min.Y; y < area.Max.Y; y++ {
		from := (y-at.Y)*source.Stride + (area.Min.X-at.X)*4
		pixels := source.Pix[from : from+area.Dx()*4]
		row := canvas.Pix[canvas.PixOffset(area.Min.X, y):]
		row = row[:len(pixels)]

		for index := 0; index+3 < len(pixels) && index+3 < len(row); index += 4 {
			alpha := uint32(pixels[index+3])

			if alpha == 0 {
				continue
			}

			rest := 255 - alpha
			row[index] = uint8(uint32(pixels[index]) + uint32(row[index])*rest/255)
			row[index+1] = uint8(uint32(pixels[index+1]) + uint32(row[index+1])*rest/255)
			row[index+2] = uint8(uint32(pixels[index+2]) + uint32(row[index+2])*rest/255)
			row[index+3] = uint8(alpha + uint32(row[index+3])*rest/255)
		}
	}
}

func blitMask(canvas *image.RGBA, mask *image.Alpha, at image.Point, ink color.NRGBA) {
	area := mask.Rect.Sub(mask.Rect.Min).Add(at).Intersect(canvas.Rect)
	red, green, blue, opacity := uint32(ink.R), uint32(ink.G), uint32(ink.B), uint32(ink.A)

	for y := area.Min.Y; y < area.Max.Y; y++ {
		from := (y-at.Y)*mask.Stride + area.Min.X - at.X
		coverage := mask.Pix[from : from+area.Dx()]
		row := canvas.Pix[canvas.PixOffset(area.Min.X, y):]

		for x, covered := range coverage {
			if covered == 0 {
				continue
			}

			pixel := row[x*4 : x*4+4 : x*4+4]
			alpha := uint32(covered) * opacity / 255

			if alpha == 255 {
				pixel[0], pixel[1], pixel[2], pixel[3] = ink.R, ink.G, ink.B, 255
				continue
			}

			rest := 255 - alpha
			pixel[0] = uint8((red*alpha + uint32(pixel[0])*rest) / 255)
			pixel[1] = uint8((green*alpha + uint32(pixel[1])*rest) / 255)
			pixel[2] = uint8((blue*alpha + uint32(pixel[2])*rest) / 255)
			pixel[3] = uint8(alpha + uint32(pixel[3])*rest/255)
		}
	}
}

func fillImage(dst *image.RGBA, area image.Rectangle, tint color.NRGBA) {
	area = area.Intersect(dst.Bounds())
	start := uint32(tint.A)
	ia := 255 - start
	pr, pg, pb := uint32(tint.R)*start/255, uint32(tint.G)*start/255, uint32(tint.B)*start/255

	for y := area.Min.Y; y < area.Max.Y; y++ {
		index := dst.PixOffset(area.Min.X, y)

		for x := area.Min.X; x < area.Max.X; x++ {
			pix := dst.Pix[index : index+4 : index+4]

			if start == 255 {
				pix[0], pix[1], pix[2], pix[3] = uint8(pr), uint8(pg), uint8(pb), 255
			} else {
				pix[0] = uint8(pr + uint32(pix[0])*ia/255)
				pix[1] = uint8(pg + uint32(pix[1])*ia/255)
				pix[2] = uint8(pb + uint32(pix[2])*ia/255)
				pix[3] = uint8(start + uint32(pix[3])*ia/255)
			}

			index += 4
		}
	}
}

func (view *View) colors(cell vt.Cell) (fg, bg color.NRGBA) {
	fgc := cell.Fg

	if cell.Attr&vt.AttrBold != 0 && fgc.Kind() == vt.ColorIndexed && fgc.Index() < 8 {
		fgc = vt.Indexed(fgc.Index() + 8)
	}

	fg = view.theme.Color(fgc, true)
	bg = view.theme.Color(cell.Bg, false)

	if cell.Attr&vt.AttrInverse != 0 {
		fg, bg = bg, fg
	}

	if cell.Attr&vt.AttrFaint != 0 {
		fg.A = faintAlpha
	}

	if cell.Attr&vt.AttrInvisible != 0 {
		fg = bg
	}

	return fg, bg
}

func (view *View) paintDecorations(fill filler, cells []vt.Cell) {
	thick := max(view.metrics.height/16, 1)

	for x, cell := range cells {
		under := cell.Attr&(vt.AttrUnderline|vt.AttrDoubleUnderline|vt.AttrCurlyUnderline) != 0
		strike := cell.Attr&vt.AttrStrike != 0

		if !under && !strike {
			continue
		}

		fg, _ := view.colors(cell)
		x0, x1 := x*view.metrics.width, (x+1)*view.metrics.width
		y := min(view.metrics.baseline+thick+1, view.metrics.height-thick)

		switch {
		case cell.Attr&vt.AttrCurlyUnderline != 0:
			for px := x0; px < x1; px++ {
				dy := 0

				if (px/2)%2 == 0 {
					dy = thick
				}

				fill(image.Rect(px, y+dy, px+1, y+dy+thick), fg)
			}
		case cell.Attr&vt.AttrDoubleUnderline != 0:
			fill(image.Rect(x0, y, x1, y+thick), fg)
			fill(image.Rect(x0, min(y+2*thick, view.metrics.height-thick), x1, min(y+3*thick, view.metrics.height)), fg)
		case under:
			fill(image.Rect(x0, y, x1, y+thick), fg)
		}

		if strike {
			sy := view.metrics.height / 2
			fill(image.Rect(x0, sy, x1, sy+thick), fg)
		}
	}
}

func (view *View) cellRect(y, x0, x1 int) image.Rectangle {
	return image.Rect(x0*view.metrics.width, y*view.metrics.height, x1*view.metrics.width, (y+1)*view.metrics.height)
}

func (view *View) paintSelection(gtx layout.Context) {
	if !view.sel.active {
		return
	}

	first, second := view.sel.bounds()
	frame := &view.frame

	for y := 0; y < frame.Rows; y++ {
		id := frame.TopLine + y

		if id < first.Line || id > second.Line {
			continue
		}

		x0, x1 := 0, frame.Cols

		if id == first.Line {
			x0 = first.Col
		}

		if id == second.Line {
			x1 = min(second.Col+1, frame.Cols)
		}

		if x1 > x0 {
			fillRect(gtx, view.cellRect(y, x0, x1), view.theme.TermSelect)
		}
	}
}

func (view *View) paintSearch(gtx layout.Context) {
	if !view.search.open || len(view.search.matches) == 0 {
		return
	}

	frame := &view.frame
	top, bottom := frame.TopLine, frame.TopLine+frame.Rows-1

	for index, match := range view.search.matches {
		if match.End.Line < top || match.Start.Line > bottom {
			continue
		}

		tint := view.theme.SearchMatch

		if index == view.search.current {
			tint = theme.WithAlpha(view.theme.Accent, 0xaa)
		}

		for id := max(match.Start.Line, top); id <= min(match.End.Line, bottom); id++ {
			x0, x1 := 0, frame.Cols

			if id == match.Start.Line {
				x0 = match.Start.Col
			}

			if id == match.End.Line {
				x1 = match.End.Col + 1
			}

			fillRect(gtx, view.cellRect(id-top, x0, x1), tint)
		}
	}
}

type cursorImage struct {
	key struct {
		cell          vt.Cell
		width, height int
		bg            color.NRGBA
		fg            color.NRGBA
	}
	img *image.RGBA
	op  paint.ImageOp
}

func (view *View) paintCursor(gtx layout.Context) {
	cur := view.frame.Cursor

	if !cur.Visible || cur.Y >= view.frame.Rows || cur.X >= view.frame.Cols {
		return
	}

	grow := float32(1)

	if view.focused {
		grow = view.cursorAlpha()

		if grow <= 0.02 {
			return
		}
	}

	cell := view.frame.Row(cur.Y)[cur.X]
	width := view.metrics.width

	if cell.Width() == 2 {
		width *= 2
	}

	bounds := image.Rect(cur.X*view.metrics.width, cur.Y*view.metrics.height, cur.X*view.metrics.width+width, (cur.Y+1)*view.metrics.height)
	shrunk := bounds

	if grow < 1 {
		cy, half := (bounds.Min.Y+bounds.Max.Y)/2, int(float32(bounds.Dy())*grow/2+0.5)
		shrunk.Min.Y, shrunk.Max.Y = cy-half, cy+half
	}

	col := view.theme.Cursor

	if !view.focused {
		kit.Border(gtx, bounds, 2, 1, theme.WithAlpha(col, 0x99))
		return
	}

	shape := view.set.CursorStyle

	if cur.Custom {
		shape = cur.Style
	}

	switch shape {
	case vt.CursorBar:
		paint.FillShape(gtx.Ops, col, clip.UniformRRect(image.Rect(bounds.Min.X, max(shrunk.Min.Y, bounds.Min.Y+1), bounds.Min.X+cursorBarWidth, min(shrunk.Max.Y, bounds.Max.Y-1)), 1).Op(gtx.Ops))
	case vt.CursorUnderline:
		cx, half := (bounds.Min.X+bounds.Max.X)/2, int(float32(bounds.Dx())*grow/2+0.5)
		fillRect(gtx, image.Rect(cx-half, bounds.Max.Y-cursorLineHeight, cx+half, bounds.Max.Y), col)
	default:
		ci := &view.cursorImg
		key := ci.key
		key.cell, key.width, key.height, key.bg, key.fg = cell, width, view.metrics.height, col, view.theme.CursorText

		if ci.img == nil || key != ci.key {
			ci.key = key
			ci.img = image.NewRGBA(image.Rect(0, 0, width, view.metrics.height))
			fillImage(ci.img, ci.img.Bounds(), col)

			if cell.Rune != 0 && cell.Rune != ' ' {
				if isBoxRune(cell.Rune) {
					img := ci.img
					view.drawBox(func(area image.Rectangle, tint color.NRGBA) { fillImage(img, area, tint) }, cell.Rune, 0, view.theme.CursorText)
				} else {
					blitGlyph(ci.img, view.glyphs.Get(cell.Rune, cellStyle(cell), int(cell.Width())), image.Point{}, view.theme.CursorText)
				}
			}

			ci.op = paint.NewImageOp(ci.img)
			ci.op.Filter = paint.FilterNearest
		}

		shifted := op.Offset(bounds.Min).Push(gtx.Ops)
		area := clip.Rect{Min: image.Pt(0, shrunk.Min.Y-bounds.Min.Y), Max: image.Pt(bounds.Dx(), shrunk.Max.Y-bounds.Min.Y)}.Push(gtx.Ops)
		ci.op.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		area.Pop()
		shifted.Pop()
	}
}

func (view *View) paintScrollbar(gtx layout.Context, size image.Point) {
	frame := &view.frame

	if frame.Offset == 0 || frame.Scrollback == 0 {
		return
	}

	total := frame.Scrollback + frame.Rows
	trackH := size.Y - 8
	thumbH := max(trackH*frame.Rows/total, view.metrics.height*2)
	top := 4 + (trackH-thumbH)*(frame.Scrollback-frame.Offset)/frame.Scrollback
	x := size.X - scrollbarWidth - 3

	tint := theme.WithAlpha(view.theme.TextFaint, 0x99)
	paint.FillShape(gtx.Ops, tint, clip.UniformRRect(image.Rect(x, top, x+scrollbarWidth, top+thumbH), 2).Op(gtx.Ops))
}

func (view *View) paintDebug(gtx layout.Context, size image.Point) {
	msg := fmt.Sprintf("%d×%d  %.2fms", view.frame.Cols, view.frame.Rows, float64(view.lastFrame.Microseconds())/1000)

	rec := op.Record(gtx.Ops)
	dims := layout.UniformInset(4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return view.kit.Label(gtx, kit.TextStyle{Color: view.theme.Accent, Mono: true}, msg)
	})
	call := rec.Stop()

	defer op.Offset(image.Pt(size.X-dims.Size.X-8, 4)).Push(gtx.Ops).Pop()
	fillRect(gtx, image.Rectangle{Max: dims.Size}, view.theme.Panel)
	call.Add(gtx.Ops)
}

func fillRect(gtx layout.Context, area image.Rectangle, tint color.NRGBA) {
	paint.FillShape(gtx.Ops, tint, clip.Rect(area).Op())
}
