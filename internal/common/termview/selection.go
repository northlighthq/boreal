package termview

import (
	"image"
	"regexp"
	"strings"
	"time"
	"unicode"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"github.com/northlighthq/vt"

	"github.com/northlighthq/windgate/internal/common/keys"
)

type selectMode uint8

const (
	selectChar selectMode = iota
	selectWord
	selectLine
)

type selection struct {
	active            bool
	dragging          bool
	mode              selectMode
	anchor, anchorEnd vt.Pos
	head              vt.Pos

	lastPress time.Time
	lastPos   image.Point
	clicks    int
}

func (selection *selection) clear() {
	selection.active = false
	selection.dragging = false
}

func (selection *selection) bounds() (vt.Pos, vt.Pos) {
	first, second := selection.anchor, selection.head

	if selection.mode != selectChar {
		if selection.head.Before(selection.anchor) {
			return selection.head, selection.anchorEnd
		}

		return selection.anchor, selection.head
	}

	if second.Before(first) {
		first, second = second, first
	}

	return first, second
}

func (view *View) pressSelection(pointerEvent pointer.Event) {
	now := time.Now()
	point := pointerEvent.Position.Round()

	selected := &view.sel

	if now.Sub(selected.lastPress) < multiClick && near(point, selected.lastPos) {
		selected.clicks = selected.clicks%3 + 1
	} else {
		selected.clicks = 1
	}

	selected.lastPress, selected.lastPos = now, point

	pos := view.posAt(pointerEvent.Position)

	if pointerEvent.Modifiers.Contain(key.ModShift) && selected.active {
		selected.head = pos
		selected.dragging = true
		return
	}

	switch selected.clicks {
	case 2:
		start, end := view.wordAt(pos)
		*selected = selection{active: true, dragging: true, mode: selectWord, anchor: start, anchorEnd: end, head: end,
			lastPress: now, lastPos: point, clicks: 2}
	case 3:
		start := vt.Pos{Line: pos.Line, Col: 0}
		end := vt.Pos{Line: pos.Line, Col: view.frame.Cols - 1}
		*selected = selection{active: true, dragging: true, mode: selectLine, anchor: start, anchorEnd: end, head: end,
			lastPress: now, lastPos: point, clicks: 3}
	default:
		*selected = selection{dragging: true, mode: selectChar, anchor: pos, head: pos, lastPress: now, lastPos: point, clicks: 1}
	}
}

func (view *View) dragSelection(pointerEvent pointer.Event) {
	selection := &view.sel

	if !selection.dragging {
		return
	}

	_, y := view.cellAt(pointerEvent.Position)

	switch {
	case y < 0:
		view.offset++
	case y >= view.frame.Rows:
		view.offset = max(view.offset-1, 0)
	}

	pos := view.posAt(pointerEvent.Position)

	switch selection.mode {
	case selectWord:
		start, end := view.wordAt(pos)

		if pos.Before(selection.anchor) {
			selection.head = start
		} else {
			selection.head = end
		}
	case selectLine:
		if pos.Before(selection.anchor) {
			selection.head = vt.Pos{Line: pos.Line, Col: 0}
		} else {
			selection.head = vt.Pos{Line: pos.Line, Col: view.frame.Cols - 1}
		}
	default:
		selection.head = pos
	}

	selection.active = selection.anchor != selection.head || selection.mode != selectChar
}

func near(first, second image.Point) bool {
	point := first.Sub(second)
	return point.X*point.X+point.Y*point.Y < 25
}

func isWordRune(letter rune) bool {
	return unicode.IsLetter(letter) || unicode.IsDigit(letter) || strings.ContainsRune("-_./~:@%+=#?&", letter)
}

func (view *View) wordAt(pos vt.Pos) (vt.Pos, vt.Pos) {
	y := pos.Line - view.frame.TopLine

	if y < 0 || y >= view.frame.Rows {
		return pos, pos
	}

	row := view.frame.Row(y)

	if !isWordRune(row[pos.Col].Rune) {
		return pos, pos
	}

	start, end := pos.Col, pos.Col

	for start > 0 && (isWordRune(row[start-1].Rune) || row[start-1].Width() == 0) {
		start--
	}

	for end < len(row)-1 && (isWordRune(row[end+1].Rune) || row[end+1].Width() == 0) {
		end++
	}

	return vt.Pos{Line: pos.Line, Col: start}, vt.Pos{Line: pos.Line, Col: end}
}

type hoverLink struct {
	active bool
	row    int
	x0, x1 int
	url    string
	pos    f32.Point
}

var urlRe = regexp.MustCompile(`https?://[^\s"'<>\x60]+`)

func (view *View) updateHover(point f32.Point, modifiers key.Modifiers) {
	view.hover.pos = point
	view.updateHoverMods(modifiers)
}

func (view *View) updateHoverMods(modifiers key.Modifiers) {
	if !modifiers.Contain(keys.Link) {
		view.hover.active = false
		return
	}

	x, y := view.cellAt(view.hover.pos)

	if y < 0 || y >= view.frame.Rows {
		view.hover.active = false
		return
	}

	row := view.frame.Row(y)

	if x >= 0 && x < len(row) && row[x].Link != 0 {
		id := row[x].Link
		x0, x1 := x, x

		for x0 > 0 && row[x0-1].Link == id {
			x0--
		}

		for x1 < len(row)-1 && row[x1+1].Link == id {
			x1++
		}

		if url := view.backend.Terminal().Link(id); url != "" {
			view.hover = hoverLink{active: true, row: y, x0: x0, x1: x1 + 1, url: url, pos: view.hover.pos}
			return
		}
	}

	runes := make([]rune, 0, len(row))
	cols := make([]int, 0, len(row))

	for index, cell := range row {
		if cell.Width() == 0 {
			continue
		}

		letter := cell.Rune

		if letter == 0 {
			letter = ' '
		}

		runes = append(runes, letter)
		cols = append(cols, index)
	}

	line := string(runes)

	for _, loc := range urlRe.FindAllStringIndex(line, -1) {
		start := len([]rune(line[:loc[0]]))
		end := start + len([]rune(line[loc[0]:loc[1]])) - 1

		if x < cols[start] || x > cols[end] {
			continue
		}

		url := strings.TrimRight(line[loc[0]:loc[1]], ".,;:)]}")
		end = start + len([]rune(url)) - 1
		view.hover = hoverLink{active: true, row: y, x0: cols[start], x1: cols[end] + 1, url: url, pos: view.hover.pos}
		return
	}

	view.hover.active = false
}

func (view *View) paintLink(gtx layout.Context) {
	if !view.hover.active {
		return
	}

	y := (view.hover.row+1)*view.metrics.height - max(view.metrics.height/8, 2)
	fillRect(gtx, image.Rect(view.hover.x0*view.metrics.width, y, view.hover.x1*view.metrics.width, y+1), view.theme.Accent)
}
