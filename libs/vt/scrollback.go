package vt

import (
	"bytes"
	"encoding/binary"
	"unicode/utf8"
)

const (
	hasForeground = 1 << iota
	hasBackground
	hasAttributes
	hasLink
	isWide
)

const (
	plainAttributes = Attr(1) << attrWidthShift
	decodeChunk     = 16 * 1024
	maxSlack        = 64
)

const (
	lineEnded   = 0
	lineWrapped = 1
)

type packedLine []byte

type scrollback struct {
	lines   []packedLine
	start   int
	size    int
	max     int
	dropped int
	scratch []byte
}

func (scrollback *scrollback) len() int {
	return scrollback.size
}

func (scrollback *scrollback) at(index int) line {
	return scrollback.lines[(scrollback.start+index)%len(scrollback.lines)].unpack(nil)
}

func (scrollback *scrollback) unpackInto(cells []Cell, index int) line {
	return scrollback.lines[(scrollback.start+index)%len(scrollback.lines)].unpack(cells)
}

func (scrollback *scrollback) push(source line) {
	if scrollback.max == 0 {
		scrollback.dropped++
		return
	}

	scrollback.scratch = appendPacked(scrollback.scratch[:0], source)

	if scrollback.size < len(scrollback.lines) {
		scrollback.lines[(scrollback.start+scrollback.size)%len(scrollback.lines)] = store(nil, scrollback.scratch)
		scrollback.size++
		return
	}

	if len(scrollback.lines) < scrollback.max {
		scrollback.lines = append(scrollback.lines, store(nil, scrollback.scratch))
		scrollback.size++
		return
	}

	scrollback.dropped++
	scrollback.lines[scrollback.start] = store(scrollback.lines[scrollback.start], scrollback.scratch)
	scrollback.start = (scrollback.start + 1) % len(scrollback.lines)
}

func (scrollback *scrollback) pop() (line, bool) {
	if scrollback.size == 0 {
		return line{}, false
	}

	last := scrollback.at(scrollback.size - 1)
	scrollback.size--
	scrollback.lines[(scrollback.start+scrollback.size)%len(scrollback.lines)] = nil
	return last, true
}

func (scrollback *scrollback) clear() {
	scrollback.dropped += scrollback.size
	scrollback.lines = nil
	scrollback.start = 0
	scrollback.size = 0
}

func store(reused packedLine, packed []byte) packedLine {
	if len(packed) == 0 {
		return nil
	}

	if cap(reused) < len(packed) || cap(reused) > len(packed)+maxSlack {
		return bytes.Clone(packed)
	}

	return append(reused[:0], packed...)
}

func appendPacked(packed []byte, source line) []byte {
	cells := source.cells[:trimmedLen(source)]

	if len(cells) == 0 && !source.wrapped {
		return packed
	}

	packed = append(packed, lineEnded)

	if source.wrapped {
		packed[len(packed)-1] = lineWrapped
	}

	for len(cells) > 0 {
		count, step := styleRun(cells)
		packed = appendStyle(packed, cells[0], count, step)

		for index := range count {
			packed = utf8.AppendRune(packed, cells[index*step].Rune)
		}

		cells = cells[count*step:]
	}

	return packed
}

func styleRun(cells []Cell) (count, step int) {
	style := cells[0]
	style.Rune = 0

	if !startsPair(cells, style) {
		for count = 1; count < len(cells); count++ {
			next := cells[count]
			next.Rune = 0

			if next != style || startsPair(cells[count:], style) {
				break
			}
		}

		return count, 1
	}

	for count*2 < len(cells) && startsPair(cells[count*2:], style) {
		count++
	}

	return count, 2
}

func startsPair(cells []Cell, style Cell) bool {
	if style.Width() != 2 || len(cells) < 2 {
		return false
	}

	lead, trail := cells[0], cells[1]
	lead.Rune = 0
	style.SetWidth(0)
	return lead.Width() == 2 && trail == style && lead.sameStyle(style)
}

func (cell Cell) sameStyle(other Cell) bool {
	return cell.Fg == other.Fg && cell.Bg == other.Bg && cell.Style() == other.Style() && cell.Link == other.Link
}

func appendStyle(packed []byte, style Cell, count, step int) []byte {
	packed = binary.AppendUvarint(packed, uint64(count))
	fieldsAt := len(packed)
	packed = append(packed, 0)
	fields := byte(0)

	if style.Fg != DefaultColor {
		fields |= hasForeground
		packed = binary.LittleEndian.AppendUint32(packed, uint32(style.Fg))
	}

	if style.Bg != DefaultColor {
		fields |= hasBackground
		packed = binary.LittleEndian.AppendUint32(packed, uint32(style.Bg))
	}

	if style.Attr != plainAttributes {
		fields |= hasAttributes
		packed = binary.LittleEndian.AppendUint16(packed, uint16(style.Attr))
	}

	if style.Link != 0 {
		fields |= hasLink
		packed = binary.LittleEndian.AppendUint16(packed, style.Link)
	}

	if step == 2 {
		fields |= isWide
	}

	packed[fieldsAt] = fields
	return packed
}

func (packedLine packedLine) unpack(cells []Cell) line {
	cells = cells[:0]

	if len(packedLine) == 0 {
		return line{cells: cells}
	}

	wrapped := packedLine[0] == lineWrapped

	for rest := packedLine[1:]; len(rest) > 0; {
		count, size := binary.Uvarint(rest)
		fields := rest[size]
		cell := Cell{Attr: plainAttributes}
		cell, rest = readStyle(cell, fields, rest[size+1:])

		for range count {
			letter, width := rune(rest[0]), 1

			if letter >= utf8.RuneSelf {
				letter, width = utf8.DecodeRune(rest)
			}

			rest = rest[width:]
			cell.Rune = letter
			cells = append(cells, cell)

			if fields&isWide != 0 {
				trail := cell
				trail.Rune = 0
				trail.SetWidth(0)
				cells = append(cells, trail)
			}
		}
	}

	return line{cells: cells, wrapped: wrapped}
}

func readStyle(cell Cell, fields byte, rest []byte) (Cell, []byte) {
	if fields&hasForeground != 0 {
		cell.Fg = Color(binary.LittleEndian.Uint32(rest))
		rest = rest[4:]
	}

	if fields&hasBackground != 0 {
		cell.Bg = Color(binary.LittleEndian.Uint32(rest))
		rest = rest[4:]
	}

	if fields&hasAttributes != 0 {
		cell.Attr = Attr(binary.LittleEndian.Uint16(rest))
		rest = rest[2:]
	}

	if fields&hasLink != 0 {
		cell.Link = binary.LittleEndian.Uint16(rest)
		rest = rest[2:]
	}

	return cell, rest
}

func (scrollback *scrollback) unpackAll(lines []line) []line {
	var chunk []Cell

	for index := range scrollback.size {
		most := 2 * len(scrollback.lines[(scrollback.start+index)%len(scrollback.lines)])

		if cap(chunk) < most {
			chunk = make([]Cell, 0, max(decodeChunk, most))
		}

		unpacked := scrollback.unpackInto(chunk, index)
		used := len(unpacked.cells)
		unpacked.cells = unpacked.cells[:used:used]
		chunk = chunk[used:used:cap(chunk)]
		lines = append(lines, unpacked)
	}

	return lines
}

func trimmedLen(source line) int {
	length := len(source.cells)

	if !source.wrapped {
		for length > 0 && emptyCell(source.cells[length-1]) {
			length--
		}
	}

	return length
}

func emptyCell(cell Cell) bool {
	return (cell.Rune == 0 || cell.Rune == ' ') && cell.Width() == 1 && cell.Style() == 0 && cell.Bg == DefaultColor && cell.Link == 0
}
