package vt

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/rivo/uniseg"
)

const (
	oscTitleIcon = 0
	oscTitle     = 2
	oscCwd       = 7
	oscLink      = 8
	oscClipboard = 52
	maxTitleLen  = 256
)

type charset uint8

const (
	charsetASCII charset = iota
	charsetDECGraphics
)

var decGraphics = [...]rune{
	'◆', '▒', '␉', '␌', '␍', '␊', '°', '±', '␤', '␋', '┘', '┐', '┌', '└', '┼', '⎺',
	'⎻', '─', '⎼', '⎽', '├', '┤', '┴', '┬', '│', '≤', '≥', 'π', '≠', '£', '·',
}

func (terminal *Terminal) runeWidth(letter rune) int {
	if letter < 0x300 {
		return 1
	}

	if width, ok := terminal.widths[letter]; ok {
		return int(width)
	}

	if terminal.widths == nil {
		terminal.widths = map[rune]uint8{}
	}

	width := uniseg.StringWidth(string(letter))
	terminal.widths[letter] = uint8(width)
	return width
}

func (terminal *Terminal) Print(letter rune) {
	if terminal.cur.charsets[terminal.cur.gl] == charsetDECGraphics && letter >= 0x60 && letter <= 0x7e {
		letter = decGraphics[letter-0x60]
	}

	width := min(terminal.runeWidth(letter), terminal.cols)

	if width == 0 {
		return
	}

	if terminal.cur.pendingWrap && terminal.modes.autowrap {
		terminal.screen.lines[terminal.cur.y].wrapped = true
		terminal.cur.x = 0
		terminal.lineFeed()
	}

	terminal.cur.pendingWrap = false

	if width == 2 && terminal.cur.x == terminal.cols-1 {
		if !terminal.modes.autowrap {
			return
		}

		terminal.screen.lines[terminal.cur.y].cells[terminal.cur.x] = blank(terminal.cur.pen.Bg)
		terminal.screen.lines[terminal.cur.y].wrapped = true
		terminal.cur.x = 0
		terminal.lineFeed()
	}

	cells := terminal.screen.lines[terminal.cur.y].cells

	if terminal.modes.insert {
		copy(cells[terminal.cur.x+width:], cells[terminal.cur.x:])
	}

	terminal.clearWide(cells, terminal.cur.x)

	if width == 2 {
		terminal.clearWide(cells, terminal.cur.x+1)
	}

	cell := terminal.cur.pen
	cell.Rune = letter
	cell.SetWidth(uint8(width))
	cells[terminal.cur.x] = cell

	if width == 2 {
		cell.Rune = 0
		cell.SetWidth(0)
		cells[terminal.cur.x+1] = cell
	}

	terminal.lastRune = letter
	terminal.cur.x += width

	if terminal.cur.x >= terminal.cols {
		terminal.cur.x = terminal.cols - 1
		terminal.cur.pendingWrap = true
	}
}

func (terminal *Terminal) PrintASCII(secret []byte) {
	if terminal.cur.charsets[terminal.cur.gl] == charsetDECGraphics || terminal.modes.insert {
		for _, value := range secret {
			terminal.Print(rune(value))
		}

		return
	}

	for len(secret) > 0 {
		x := terminal.cur.x

		if terminal.cur.pendingWrap || x >= terminal.cols-1 {
			terminal.Print(rune(secret[0]))
			secret = secret[1:]
			continue
		}

		count := min(len(secret), terminal.cols-1-x)
		cells := terminal.screen.lines[terminal.cur.y].cells
		terminal.clearWide(cells, x)

		if cells[x+count-1].Width() == 2 && x+count < len(cells) {
			cells[x+count] = blank(cells[x+count].Bg)
		}

		cell := terminal.cur.pen
		cell.SetWidth(1)

		for index, value := range secret[:count] {
			cell.Rune = rune(value)
			cells[x+index] = cell
		}

		terminal.lastRune = rune(secret[count-1])
		terminal.cur.x += count
		secret = secret[count:]
	}
}

func (terminal *Terminal) clearWide(cells []Cell, x int) {
	if x >= len(cells) {
		return
	}

	switch {
	case cells[x].Width() == 2 && x+1 < len(cells):
		cells[x+1] = blank(cells[x+1].Bg)
	case cells[x].Width() == 0 && x > 0:
		cells[x-1] = blank(cells[x-1].Bg)
	}
}

func (terminal *Terminal) Execute(value byte) {
	switch value {
	case 0x07:
		if terminal.onBell != nil {
			terminal.onBell()
		}
	case 0x08:
		terminal.cur.pendingWrap = false
		terminal.cur.x = max(terminal.cur.x-1, 0)
	case 0x09:
		terminal.tabForward(1)
	case 0x0a, 0x0b, 0x0c:
		terminal.lineFeed()

		if terminal.modes.newline {
			terminal.cur.x = 0
		}
	case 0x0d:
		terminal.cur.pendingWrap = false
		terminal.cur.x = 0
	case 0x0e:
		terminal.cur.gl = 1
	case 0x0f:
		terminal.cur.gl = 0
	}
}

func (terminal *Terminal) ESC(inter []byte, final byte) {
	if len(inter) == 1 {
		terminal.escIntermediate(inter[0], final)
		return
	}

	switch final {
	case '7':
		terminal.saveCursor()
	case '8':
		terminal.restoreCursor()
	case 'D':
		terminal.lineFeed()
	case 'E':
		terminal.lineFeed()
		terminal.cur.x = 0
	case 'M':
		terminal.reverseIndex()
	case 'H':
		terminal.tabs[terminal.cur.x] = true
	case 'c':
		terminal.reset()
	case '=':
		terminal.modes.keypadApp = true
	case '>':
		terminal.modes.keypadApp = false
	}
}

func (terminal *Terminal) escIntermediate(inter, final byte) {
	switch inter {
	case '(', ')':
		gap := 0

		if inter == ')' {
			gap = 1
		}

		terminal.cur.charsets[gap] = charsetASCII

		if final == '0' {
			terminal.cur.charsets[gap] = charsetDECGraphics
		}
	case '#':
		if final == '8' {
			terminal.screenAlignment()
		}
	}
}

func (terminal *Terminal) OSC(data []byte) {
	num, rest, ok := bytes.Cut(data, []byte{';'})

	if !ok {
		return
	}

	code, err := strconv.Atoi(string(num))

	if err != nil {
		return
	}

	switch code {
	case oscTitleIcon, oscTitle:
		terminal.title = strings.ToValidUTF8(string(rest[:min(len(rest), maxTitleLen)]), "")

		if terminal.onTitle != nil {
			terminal.onTitle(terminal.title)
		}
	case oscCwd:
		terminal.setCwd(string(rest))
	case oscLink:
		terminal.setLink(rest)
	case oscClipboard:
		terminal.setClipboard(rest)
	}
}

func (terminal *Terminal) lineFeed() {
	terminal.cur.pendingWrap = false

	if terminal.cur.y == terminal.bot {
		terminal.scrollUp(1)
		return
	}

	if terminal.cur.y < terminal.rows-1 {
		terminal.cur.y++
	}
}

func (terminal *Terminal) reverseIndex() {
	terminal.cur.pendingWrap = false

	if terminal.cur.y == terminal.top {
		terminal.scrollDown(1)
		return
	}

	if terminal.cur.y > 0 {
		terminal.cur.y--
	}
}

func (terminal *Terminal) scrollUp(count int) {
	terminal.scrollRegionUp(terminal.top, count, terminal.screen == terminal.primary && terminal.top == 0)
}

func (terminal *Terminal) scrollDown(count int) {
	terminal.scrollRegionDown(terminal.top, count)
}

func (terminal *Terminal) scrollRegionUp(top, count int, toScrollback bool) {
	count = min(count, terminal.bot-top+1)
	lines := terminal.screen.lines

	for range count {
		gone := lines[top]
		copy(lines[top:terminal.bot], lines[top+1:terminal.bot+1])

		if toScrollback {
			terminal.sb.push(gone)
		}

		gone.reset(terminal.cols, terminal.cur.pen.Bg)
		lines[terminal.bot] = gone
	}
}

func (terminal *Terminal) scrollRegionDown(top, count int) {
	count = min(count, terminal.bot-top+1)
	lines := terminal.screen.lines

	for range count {
		gone := lines[terminal.bot]
		copy(lines[top+1:terminal.bot+1], lines[top:terminal.bot])
		gone.reset(terminal.cols, terminal.cur.pen.Bg)
		lines[top] = gone
	}
}

func (terminal *Terminal) tabForward(count int) {
	terminal.cur.pendingWrap = false

	for ; count > 0 && terminal.cur.x < terminal.cols-1; count-- {
		terminal.cur.x++

		for terminal.cur.x < terminal.cols-1 && !terminal.tabs[terminal.cur.x] {
			terminal.cur.x++
		}
	}
}

func (terminal *Terminal) tabBackward(count int) {
	terminal.cur.pendingWrap = false

	for ; count > 0 && terminal.cur.x > 0; count-- {
		terminal.cur.x--

		for terminal.cur.x > 0 && !terminal.tabs[terminal.cur.x] {
			terminal.cur.x--
		}
	}
}

func (terminal *Terminal) savedIndex() int {
	if terminal.screen == terminal.alt {
		return 1
	}

	return 0
}

func (terminal *Terminal) saveCursor() {
	terminal.saved[terminal.savedIndex()] = terminal.cur
}

func (terminal *Terminal) restoreCursor() {
	terminal.cur = terminal.saved[terminal.savedIndex()]
	terminal.cur.x = min(terminal.cur.x, terminal.cols-1)
	terminal.cur.y = min(terminal.cur.y, terminal.rows-1)
}

func (terminal *Terminal) screenAlignment() {
	for index := range terminal.screen.lines {
		for x := range terminal.screen.lines[index].cells {
			terminal.screen.lines[index].cells[x] = Cell{Rune: 'E', Attr: 1 << attrWidthShift}
		}
	}

	terminal.top, terminal.bot = 0, terminal.rows-1
	terminal.cur.x, terminal.cur.y = 0, 0
}

func (terminal *Terminal) setAltScreen(on, saveCursor, clear bool) {
	if on == (terminal.screen == terminal.alt) {
		return
	}

	if on {
		if saveCursor {
			terminal.saved[0] = terminal.cur
		}

		terminal.screen = terminal.alt

		if clear {
			for index := range terminal.alt.lines {
				terminal.alt.lines[index].reset(terminal.cols, DefaultColor)
			}
		}

		return
	}

	terminal.screen = terminal.primary

	if saveCursor {
		terminal.cur = terminal.saved[0]
		terminal.cur.x = min(terminal.cur.x, terminal.cols-1)
		terminal.cur.y = min(terminal.cur.y, terminal.rows-1)
	}
}
