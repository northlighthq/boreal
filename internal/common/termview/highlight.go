package termview

import (
	"regexp"
	"unicode/utf8"

	"github.com/northlighthq/vt"
)

var markInk = vt.RGB(16, 16, 16)

type Mark struct {
	Re    *regexp.Regexp
	Color vt.Color
}

func (view *View) SetMarks(marks []Mark) {
	view.marks = marks
	view.cache.invalidate()
}

func plain(cell vt.Cell) bool {
	return cell.Fg.Kind() == vt.ColorDefault && cell.Bg.Kind() == vt.ColorDefault && cell.Attr&(vt.AttrInverse|vt.AttrInvisible) == 0 && cell.Link == 0
}

func (view *View) highlight(cells []vt.Cell) []vt.Cell {
	if (!view.set.Highlight && len(view.marks) == 0) || view.frame.AltScreen {
		return cells
	}

	text, hasPlain := view.rowText(cells)
	view.found = view.found[:0]

	if view.set.Highlight && hasPlain {
		view.found = findPatterns(view.found, text)
	}

	if len(view.found) == 0 && len(view.marks) == 0 {
		return cells
	}

	view.colored = append(view.colored[:0], cells...)

	for _, found := range view.found {
		for column := view.columns[found.start]; column < view.columns[found.end]; column++ {
			if plain(view.colored[column]) {
				view.colored[column].Fg = found.color
			}
		}
	}

	for _, mark := range view.marks {
		view.paintMark(mark, text)
	}

	return view.colored
}

func (view *View) rowText(cells []vt.Cell) (text string, hasPlain bool) {
	end := len(cells)

	for end > 0 && (cells[end-1].Rune == 0 || cells[end-1].Rune == ' ') {
		end--
	}

	view.columns, view.text = view.columns[:0], view.text[:0]

	for column, cell := range cells[:end] {
		letter := cell.Rune

		if letter == 0 {
			letter = ' '
		}

		hasPlain = hasPlain || (letter > ' ' && plain(cell))
		view.text = utf8.AppendRune(view.text, letter)

		for len(view.columns) < len(view.text) {
			view.columns = append(view.columns, column)
		}
	}

	view.columns = append(view.columns, end)
	return string(view.text), hasPlain
}

func (view *View) paintMark(mark Mark, text string) {
	for _, match := range mark.Re.FindAllStringIndex(text, -1) {
		if match[0] == match[1] {
			continue
		}

		for column := view.columns[match[0]]; column < view.columns[match[1]]; column++ {
			cell := &view.colored[column]
			cell.Fg, cell.Bg = markInk, mark.Color
			cell.Attr &^= vt.AttrInverse | vt.AttrInvisible
		}
	}
}
