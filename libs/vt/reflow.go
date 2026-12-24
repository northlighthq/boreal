package vt

func (terminal *Terminal) reflow(cols, rows int, cur *cursor) {
	buffer := terminal.primary
	oldCols := terminal.cols

	last := cur.y

	for y := len(buffer.lines) - 1; y > last; y-- {
		if !lineEmpty(buffer.lines[y]) {
			last = y
			break
		}
	}

	sbLen := terminal.sb.len()
	phys := make([]line, 0, sbLen+last+1)

	phys = terminal.sb.unpackAll(phys)

	curPhys := len(phys) + cur.y
	phys = append(phys, buffer.lines[:last+1]...)

	logicals := make([][]Cell, 0, len(phys))
	curLogical, curOffset := -1, 0
	var acc []Cell
	start := 0

	for index, row := range phys {
		cells := row.cells

		if len(cells) > oldCols {
			cells = cells[:oldCols]
		}

		if index == curPhys {
			curLogical = len(logicals)
			curOffset = cur.x

			for _, row := range phys[start:index] {
				curOffset += min(len(row.cells), oldCols)
			}
		}

		if row.wrapped && index != len(phys)-1 {
			continue
		}

		keep := -1

		if curLogical == len(logicals) {
			keep = curOffset
		}

		if start == index {
			logicals = append(logicals, trimBlankView(cells, keep))
		} else {
			acc = acc[:0]

			for _, row := range phys[start:index] {
				acc = append(acc, row.cells[:min(len(row.cells), oldCols)]...)
			}

			acc = append(acc, cells...)
			logicals = append(logicals, trimBlank(acc, keep))
		}

		start = index + 1
	}

	out := make([]line, 0, len(logicals))
	curLine, curX := 0, 0

	for li, cells := range logicals {
		first := len(out)
		var widths []int

		if len(cells) == 0 {
			out = append(out, line{})
			widths = append(widths, 0)
		}

		for len(cells) > 0 {
			count := min(cols, len(cells))

			if count < len(cells) && count > 1 && cells[count-1].Width() == 2 {
				count--
			}

			row := line{cells: cells[:count:count]}
			cells = cells[count:]
			row.wrapped = len(cells) > 0

			if row.wrapped && count < cols {
				row = padLine(row, cols)
			}

			out = append(out, row)

			if li == curLogical {
				widths = append(widths, count)
			}
		}

		if li != curLogical {
			continue
		}

		curLine, curX = first, curOffset

		for index, width := range widths {
			if curX < width || index == len(widths)-1 {
				break
			}

			curX -= width
			curLine++
		}

		switch {
		case curX == cols:
			curX = cols - 1
		case curX > cols:
			curLine++
			curX -= cols

			if curLine >= len(out) {
				out = append(out, line{})
			}
		}
	}

	startRow := max(len(out)-rows, 0)
	startRow = min(startRow, curLine)

	terminal.sb.clear()
	terminal.sb.lines = make([]packedLine, 0, min(startRow, terminal.sb.max))

	for _, row := range out[:startRow] {
		terminal.sb.push(row)
	}

	screen := make([]line, rows)

	for index := range screen {
		screen[index] = newLine(cols, DefaultColor)

		if startRow+index < len(out) {
			copy(screen[index].cells, out[startRow+index].cells)
			screen[index].wrapped = out[startRow+index].wrapped
		}
	}

	buffer.lines = screen

	cur.y = min(curLine-startRow, rows-1)
	cur.x = min(curX, cols-1)
	cur.pendingWrap = false
}

func padLine(row line, cols int) line {
	padded := newLine(cols, DefaultColor)
	copy(padded.cells, row.cells)
	padded.wrapped = row.wrapped
	return padded
}

func lineEmpty(row line) bool {
	for _, cell := range row.cells {
		if cell.Rune != 0 || cell.Bg != DefaultColor {
			return false
		}
	}

	return true
}

func trimBlank(cells []Cell, keep int) []Cell {
	view := trimBlankView(cells, keep)
	out := make([]Cell, len(view))
	copy(out, view)
	return out
}

func trimBlankView(cells []Cell, keep int) []Cell {
	count := len(cells)

	for count > 0 && cells[count-1].Rune == 0 && cells[count-1].Bg == DefaultColor && cells[count-1].Style() == 0 {
		count--
	}

	if keep >= 0 {
		count = max(count, min(keep, len(cells)))
	}

	return cells[:count:count]
}
