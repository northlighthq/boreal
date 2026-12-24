package vt

type line struct {
	cells   []Cell
	wrapped bool
}

func newLine(cols int, bg Color) line {
	row := line{cells: make([]Cell, cols)}
	row.clear(0, cols, bg)
	return row
}

func (row *line) clear(from, to int, bg Color) {
	to = min(to, len(row.cells))

	for index := max(from, 0); index < to; index++ {
		row.cells[index] = blank(bg)
	}
}

func (row *line) reset(cols int, bg Color) {
	if cap(row.cells) < cols {
		row.cells = make([]Cell, cols)
	}

	row.cells = row.cells[:cols]
	row.wrapped = false
	row.clear(0, cols, bg)
}

func (row *line) resize(cols int) {
	old := len(row.cells)

	if cols <= old {
		row.cells = row.cells[:cols]
		return
	}

	if cap(row.cells) < cols {
		cells := make([]Cell, cols)
		copy(cells, row.cells)
		row.cells = cells
	}

	row.cells = row.cells[:cols]
	row.clear(old, cols, DefaultColor)
}

type buffer struct {
	lines []line
}

func newBuffer(cols, rows int) *buffer {
	second := &buffer{lines: make([]line, rows)}

	for index := range second.lines {
		second.lines[index] = newLine(cols, DefaultColor)
	}

	return second
}
