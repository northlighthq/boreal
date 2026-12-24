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

func (v *View) SetMarks(marks []Mark) {
	v.marks = marks
	v.cache.invalidate()
}

func plain(c vt.Cell) bool {
	return c.Fg.Kind() == vt.ColorDefault && c.Bg.Kind() == vt.ColorDefault && c.Attr&(vt.AttrInverse|vt.AttrInvisible) == 0 && c.Link == 0
}

func (v *View) highlight(cells []vt.Cell) []vt.Cell {
	if (!v.set.Highlight && len(v.marks) == 0) || v.frame.AltScreen {
		return cells
	}

	text, hasPlain := v.rowText(cells)
	v.found = v.found[:0]

	if v.set.Highlight && hasPlain {
		v.found = findPatterns(v.found, text)
	}

	if len(v.found) == 0 && len(v.marks) == 0 {
		return cells
	}

	v.colored = append(v.colored[:0], cells...)

	for _, found := range v.found {
		for column := v.columns[found.start]; column < v.columns[found.end]; column++ {
			if plain(v.colored[column]) {
				v.colored[column].Fg = found.color
			}
		}
	}

	for _, mark := range v.marks {
		v.paintMark(mark, text)
	}

	return v.colored
}

func (v *View) rowText(cells []vt.Cell) (text string, hasPlain bool) {
	end := len(cells)

	for end > 0 && (cells[end-1].Rune == 0 || cells[end-1].Rune == ' ') {
		end--
	}

	v.columns, v.text = v.columns[:0], v.text[:0]

	for column, cell := range cells[:end] {
		letter := cell.Rune

		if letter == 0 {
			letter = ' '
		}

		hasPlain = hasPlain || (letter > ' ' && plain(cell))
		v.text = utf8.AppendRune(v.text, letter)

		for len(v.columns) < len(v.text) {
			v.columns = append(v.columns, column)
		}
	}

	v.columns = append(v.columns, end)
	return string(v.text), hasPlain
}

func (v *View) paintMark(mark Mark, text string) {
	for _, match := range mark.Re.FindAllStringIndex(text, -1) {
		if match[0] == match[1] {
			continue
		}

		for column := v.columns[match[0]]; column < v.columns[match[1]]; column++ {
			cell := &v.colored[column]
			cell.Fg, cell.Bg = markInk, mark.Color
			cell.Attr &^= vt.AttrInverse | vt.AttrInvisible
		}
	}
}
