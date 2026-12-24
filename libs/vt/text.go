package vt

import (
	"strings"
	"unicode"
)

type Pos struct {
	Line, Col int
}

func (pos Pos) Before(other Pos) bool {
	return pos.Line < other.Line || (pos.Line == other.Line && pos.Col < other.Col)
}

type Match struct {
	Start, End Pos
}

func (match Match) Contains(pos Pos) bool {
	return !pos.Before(match.Start) && !match.End.Before(pos)
}

func (terminal *Terminal) visibleSB() int {
	if terminal.screen != terminal.primary {
		return 0
	}

	return terminal.sb.len()
}

func (terminal *Terminal) lineAt(id int) (line, bool) {
	rel := id - terminal.sb.dropped
	sb := terminal.visibleSB()

	if rel < 0 || rel >= sb+terminal.rows {
		return line{}, false
	}

	if rel < sb {
		stored := terminal.sb.unpackInto(terminal.unpacked, rel)
		terminal.unpacked = stored.cells
		return stored, true
	}

	return terminal.screen.lines[rel-sb], true
}

func (terminal *Terminal) lineRange() (first, last int) {
	first = terminal.sb.dropped
	return first, first + terminal.visibleSB() + terminal.rows - 1
}

func (terminal *Terminal) TextRange(pos, second Pos) string {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()

	if second.Before(pos) {
		pos, second = second, pos
	}

	first, last := terminal.lineRange()
	pos.Line = max(pos.Line, first)
	second.Line = min(second.Line, last)

	var sb strings.Builder

	for id := pos.Line; id <= second.Line; id++ {
		list, ok := terminal.lineAt(id)

		if !ok {
			continue
		}

		from, to := 0, len(list.cells)-1

		if id == pos.Line {
			from = pos.Col
		}

		if id == second.Line {
			to = min(second.Col, len(list.cells)-1)
		}

		var row strings.Builder

		for x := max(from, 0); x <= to; x++ {
			cell := list.cells[x]

			if cell.Width() == 0 {
				continue
			}

			if cell.Rune == 0 {
				row.WriteByte(' ')
				continue
			}

			row.WriteRune(cell.Rune)
		}

		text := row.String()

		if !list.wrapped || id == second.Line {
			text = strings.TrimRight(text, " ")
		}

		sb.WriteString(text)

		if id != second.Line && !list.wrapped {
			sb.WriteString("\r\n")
		}
	}

	return sb.String()
}

func (terminal *Terminal) Find(query string, matchCase bool) []Match {
	if query == "" {
		return nil
	}

	terminal.mu.Lock()
	defer terminal.mu.Unlock()

	wanted := []rune(query)

	if !matchCase {
		wanted = []rune(strings.ToLower(query))
	}

	var out []Match
	first, last := terminal.lineRange()
	runes := make([]rune, 0, terminal.cols)
	pos := make([]Pos, 0, terminal.cols)

	flush := func() {
		for index := 0; index+len(wanted) <= len(runes); index++ {
			if !runesEqual(runes[index:index+len(wanted)], wanted) {
				continue
			}

			out = append(out, Match{Start: pos[index], End: pos[index+len(wanted)-1]})
			index += len(wanted) - 1
		}

		runes, pos = runes[:0], pos[:0]
	}

	for id := first; id <= last; id++ {
		row, ok := terminal.lineAt(id)

		if !ok {
			continue
		}

		for x, cell := range row.cells {
			if cell.Width() == 0 {
				continue
			}

			letter := cell.Rune

			if letter == 0 {
				letter = ' '
			}

			if !matchCase {
				letter = unicode.ToLower(letter)
			}

			runes = append(runes, letter)
			pos = append(pos, Pos{Line: id, Col: x})
		}

		if !row.wrapped {
			flush()
		}
	}

	flush()

	return out
}

func runesEqual(first, second []rune) bool {
	for index := range first {
		if first[index] != second[index] {
			return false
		}
	}

	return true
}

func (terminal *Terminal) ClearScrollback() {
	terminal.mu.Lock()
	terminal.sb.clear()
	terminal.mu.Unlock()
	terminal.gen.Add(1)
}

func (terminal *Terminal) Clear() {
	terminal.mu.Lock()
	terminal.sb.clear()
	terminal.eraseDisplay(2)
	terminal.cur.x, terminal.cur.y = 0, 0
	terminal.mu.Unlock()
	terminal.gen.Add(1)
}
