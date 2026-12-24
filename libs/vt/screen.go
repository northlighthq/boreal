package vt

type line struct {
	cells   []Cell
	wrapped bool
}

func newLine(cols int, bg Color) line {
	l := line{cells: make([]Cell, cols)}
	l.clear(0, cols, bg)
	return l
}

func (l *line) clear(from, to int, bg Color) {
	to = min(to, len(l.cells))

	for i := max(from, 0); i < to; i++ {
		l.cells[i] = blank(bg)
	}
}

func (l *line) reset(cols int, bg Color) {
	if cap(l.cells) < cols {
		l.cells = make([]Cell, cols)
	}

	l.cells = l.cells[:cols]
	l.wrapped = false
	l.clear(0, cols, bg)
}

func (l *line) resize(cols int) {
	old := len(l.cells)

	if cols <= old {
		l.cells = l.cells[:cols]
		return
	}

	if cap(l.cells) < cols {
		cells := make([]Cell, cols)
		copy(cells, l.cells)
		l.cells = cells
	}

	l.cells = l.cells[:cols]
	l.clear(old, cols, DefaultColor)
}

type buffer struct {
	lines []line
}

func newBuffer(cols, rows int) *buffer {
	b := &buffer{lines: make([]line, rows)}

	for i := range b.lines {
		b.lines[i] = newLine(cols, DefaultColor)
	}

	return b
}
