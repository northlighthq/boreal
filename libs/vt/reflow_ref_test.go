package vt

func (terminal *Terminal) reflowOld(cols, rows int, cur *cursor) {
	buffer := terminal.primary
	oldCols := terminal.cols

	last := cur.y

	for y := len(buffer.lines) - 1; y > last; y-- {
		if !lineEmpty(buffer.lines[y]) {
			last = y
			break
		}
	}

	var phys []line

	for index := 0; index < terminal.sb.len(); index++ {
		phys = append(phys, terminal.sb.at(index))
	}

	curPhys := len(phys) + cur.y
	phys = append(phys, buffer.lines[:last+1]...)

	type logical struct {
		cells []Cell
	}
	var logicals []logical
	curLogical, curOffset := -1, 0
	var acc []Cell

	for index, row := range phys {
		if index == curPhys {
			curLogical = len(logicals)
			curOffset = len(acc) + cur.x
		}

		cells := row.cells

		if len(cells) > oldCols {
			cells = cells[:oldCols]
		}

		acc = append(acc, cells...)

		if !row.wrapped || index == len(phys)-1 {
			keep := -1

			if curLogical == len(logicals) {
				keep = curOffset
			}

			logicals = append(logicals, logical{cells: trimBlankOld(acc, keep)})
			acc = nil
		}
	}

	var out []line
	curLine, curX := 0, 0

	for li, lg := range logicals {
		cells := lg.cells
		var widths []int

		if len(cells) == 0 {
			out = append(out, newLine(cols, DefaultColor))
			widths = append(widths, 0)
		}

		for len(cells) > 0 {
			count := min(cols, len(cells))

			if count < len(cells) && count > 1 && cells[count-1].Width() == 2 {
				count--
			}

			row := newLine(cols, DefaultColor)
			copy(row.cells, cells[:count])
			cells = cells[count:]
			row.wrapped = len(cells) > 0
			out = append(out, row)
			widths = append(widths, count)
		}

		if li != curLogical {
			continue
		}

		first := len(out) - len(widths)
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
				out = append(out, newLine(cols, DefaultColor))
			}
		}
	}

	startRow := max(len(out)-rows, 0)
	startRow = min(startRow, curLine)

	terminal.sb.clear()

	for _, row := range out[:startRow] {
		terminal.sb.push(row)
	}

	screen := make([]line, rows)

	for index := range screen {
		if startRow+index < len(out) {
			screen[index] = out[startRow+index]
		} else {
			screen[index] = newLine(cols, DefaultColor)
		}
	}

	buffer.lines = screen

	cur.y = min(curLine-startRow, rows-1)
	cur.x = min(curX, cols-1)
	cur.pendingWrap = false
}

func trimBlankOld(cells []Cell, keep int) []Cell {
	count := len(cells)

	for count > 0 && cells[count-1].Rune == 0 && cells[count-1].Bg == DefaultColor && cells[count-1].Style() == 0 {
		count--
	}

	if keep >= 0 {
		count = max(count, min(keep, len(cells)))
	}

	out := make([]Cell, count)
	copy(out, cells[:count])
	return out
}

func (terminal *Terminal) resizeOld(cols, rows int) {
	cols, rows = max(cols, 1), max(rows, 1)

	terminal.mu.Lock()
	defer terminal.mu.Unlock()

	if cols == terminal.cols && rows == terminal.rows {
		return
	}

	if cols != terminal.cols {
		cur := &terminal.cur

		if terminal.screen == terminal.alt {
			cur = &terminal.saved[0]
		}

		terminal.reflowOld(cols, rows, cur)
		terminal.cols = cols
	} else {
		terminal.resizeBuffer(terminal.primary, cols, rows, true)
	}

	terminal.resizeBuffer(terminal.alt, cols, rows, false)

	terminal.cols, terminal.rows = cols, rows
	terminal.top, terminal.bot = 0, rows-1
	terminal.resetTabs()

	terminal.cur.x = min(terminal.cur.x, cols-1)
	terminal.cur.y = min(terminal.cur.y, rows-1)
	terminal.cur.pendingWrap = false

	for index := range terminal.saved {
		terminal.saved[index].x = min(terminal.saved[index].x, cols-1)
		terminal.saved[index].y = min(terminal.saved[index].y, rows-1)
	}

	terminal.gen.Add(1)
}
