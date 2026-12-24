package vt

import (
	"fmt"

	"github.com/northlighthq/vt/parser"
)

const (
	decCKM          = 1
	decOM           = 6
	decAWM          = 7
	decTCEM         = 25
	decAltScreen    = 47
	mouseX10        = 9
	mouseClick      = 1000
	mouseDrag       = 1002
	mouseMotion     = 1003
	focusEvents     = 1004
	mouseSGR        = 1006
	decAltScreen2   = 1047
	decSaveCursor   = 1048
	decAltScreenSav = 1049
	bracketedPaste  = 2004
)

const (
	ansiIRM = 4
	ansiLNM = 20
)

func (terminal *Terminal) CSI(params *parser.Params, inter []byte, final byte) {
	if len(inter) > 0 {
		terminal.csiPrefixed(params, inter, final)
		return
	}

	if final != 'b' {
		defer func() { terminal.lastRune = 0 }()
	}

	switch final {
	case '@':
		terminal.insertChars(params.Get(0, 1))
	case 'A':
		terminal.cursorUp(params.Get(0, 1))
	case 'B', 'e':
		terminal.cursorDown(params.Get(0, 1))
	case 'C', 'a':
		terminal.moveTo(terminal.cur.x+params.Get(0, 1), terminal.cur.y)
	case 'D':
		terminal.moveTo(terminal.cur.x-params.Get(0, 1), terminal.cur.y)
	case 'E':
		terminal.cursorDown(params.Get(0, 1))
		terminal.cur.x = 0
	case 'F':
		terminal.cursorUp(params.Get(0, 1))
		terminal.cur.x = 0
	case 'G', '`':
		terminal.moveTo(params.Get(0, 1)-1, terminal.cur.y)
	case 'H', 'f':
		terminal.cursorPosition(params.Get(0, 1)-1, params.Get(1, 1)-1)
	case 'I':
		terminal.tabForward(params.Get(0, 1))
	case 'J':
		terminal.eraseDisplay(params.Raw(0))
	case 'K':
		terminal.eraseLine(params.Raw(0))
	case 'L':
		terminal.insertLines(params.Get(0, 1))
	case 'M':
		terminal.deleteLines(params.Get(0, 1))
	case 'P':
		terminal.deleteChars(params.Get(0, 1))
	case 'S':
		terminal.scrollUp(params.Get(0, 1))
	case 'T':
		terminal.scrollDown(params.Get(0, 1))
	case 'X':
		terminal.eraseChars(params.Get(0, 1))
	case 'Z':
		terminal.tabBackward(params.Get(0, 1))
	case 'b':
		terminal.repeat(params.Get(0, 1))
	case 'c':
		terminal.reply([]byte("\x1b[?62;22c"))
	case 'd':
		terminal.cursorPosition(params.Get(0, 1)-1, terminal.cur.x)
	case 'g':
		terminal.clearTabs(params.Raw(0))
	case 'h', 'l':
		for index := 0; index < max(params.Len(), 1); index++ {
			terminal.setANSIMode(params.Raw(index), final == 'h')
		}
	case 'm':
		terminal.sgr(params)
	case 'n':
		terminal.deviceStatus(params.Raw(0))
	case 'r':
		terminal.setScrollRegion(params.Get(0, 1)-1, params.Get(1, terminal.rows)-1)
	case 's':
		terminal.saveCursor()
	case 'u':
		terminal.restoreCursor()
	}
}

func (terminal *Terminal) csiPrefixed(params *parser.Params, inter []byte, final byte) {
	switch {
	case inter[0] == '?' && (final == 'h' || final == 'l'):
		for index := 0; index < params.Len(); index++ {
			terminal.setDECMode(params.Raw(index), final == 'h')
		}
	case inter[0] == '>' && final == 'c':
		terminal.reply([]byte("\x1b[>0;10;1c"))
	case inter[0] == ' ' && final == 'q':
		terminal.setCursorStyle(params.Raw(0))
	case inter[0] == '!' && final == 'p':
		terminal.softReset()
	}
}

func (terminal *Terminal) moveTo(x, y int) {
	terminal.cur.pendingWrap = false
	terminal.cur.x = min(max(x, 0), terminal.cols-1)
	terminal.cur.y = min(max(y, 0), terminal.rows-1)
}

func (terminal *Terminal) cursorUp(count int) {
	limit := 0

	if terminal.cur.y >= terminal.top {
		limit = terminal.top
	}

	terminal.moveTo(terminal.cur.x, max(terminal.cur.y-count, limit))
}

func (terminal *Terminal) cursorDown(count int) {
	limit := terminal.rows - 1

	if terminal.cur.y <= terminal.bot {
		limit = terminal.bot
	}

	terminal.moveTo(terminal.cur.x, min(terminal.cur.y+count, limit))
}

func (terminal *Terminal) cursorPosition(row, col int) {
	if !terminal.modes.origin {
		terminal.moveTo(col, row)
		return
	}

	terminal.moveTo(col, min(row+terminal.top, terminal.bot))
}

func (terminal *Terminal) eraseDisplay(mode int) {
	bg := terminal.cur.pen.Bg
	lines := terminal.screen.lines

	switch mode {
	case 0:
		terminal.eraseLine(0)

		for y := terminal.cur.y + 1; y < terminal.rows; y++ {
			lines[y].reset(terminal.cols, bg)
		}
	case 1:
		terminal.eraseLine(1)

		for y := 0; y < terminal.cur.y; y++ {
			lines[y].reset(terminal.cols, bg)
		}
	case 2:
		for y := range lines {
			lines[y].reset(terminal.cols, bg)
		}
	case 3:
		terminal.sb.clear()
	}
}

func (terminal *Terminal) eraseLine(mode int) {
	terminal.cur.pendingWrap = false
	row := &terminal.screen.lines[terminal.cur.y]
	bg := terminal.cur.pen.Bg

	switch mode {
	case 0:
		row.clear(terminal.cur.x, terminal.cols, bg)
		row.wrapped = false
	case 1:
		row.clear(0, terminal.cur.x+1, bg)
	case 2:
		row.clear(0, terminal.cols, bg)
		row.wrapped = false
	}
}

func (terminal *Terminal) eraseChars(count int) {
	terminal.cur.pendingWrap = false
	terminal.screen.lines[terminal.cur.y].clear(terminal.cur.x, terminal.cur.x+count, terminal.cur.pen.Bg)
}

func (terminal *Terminal) insertChars(count int) {
	terminal.cur.pendingWrap = false
	cells := terminal.screen.lines[terminal.cur.y].cells
	count = min(count, terminal.cols-terminal.cur.x)

	copy(cells[terminal.cur.x+count:], cells[terminal.cur.x:])
	terminal.screen.lines[terminal.cur.y].clear(terminal.cur.x, terminal.cur.x+count, terminal.cur.pen.Bg)
}

func (terminal *Terminal) deleteChars(count int) {
	terminal.cur.pendingWrap = false
	cells := terminal.screen.lines[terminal.cur.y].cells
	count = min(count, terminal.cols-terminal.cur.x)

	copy(cells[terminal.cur.x:], cells[terminal.cur.x+count:])
	terminal.screen.lines[terminal.cur.y].clear(terminal.cols-count, terminal.cols, terminal.cur.pen.Bg)
}

func (terminal *Terminal) insertLines(count int) {
	if terminal.cur.y < terminal.top || terminal.cur.y > terminal.bot {
		return
	}

	terminal.scrollRegionDown(terminal.cur.y, count)
	terminal.cur.x = 0
	terminal.cur.pendingWrap = false
}

func (terminal *Terminal) deleteLines(count int) {
	if terminal.cur.y < terminal.top || terminal.cur.y > terminal.bot {
		return
	}

	terminal.scrollRegionUp(terminal.cur.y, count, false)
	terminal.cur.x = 0
	terminal.cur.pendingWrap = false
}

func (terminal *Terminal) repeat(count int) {
	if terminal.lastRune == 0 {
		return
	}

	letter := terminal.lastRune

	for range min(count, terminal.cols*terminal.rows) {
		terminal.Print(letter)
	}
}

func (terminal *Terminal) clearTabs(mode int) {
	switch mode {
	case 0:
		terminal.tabs[terminal.cur.x] = false
	case 3:
		clear(terminal.tabs)
	}
}

func (terminal *Terminal) setScrollRegion(top, bot int) {
	bot = min(bot, terminal.rows-1)

	if top >= bot {
		return
	}

	terminal.top, terminal.bot = top, bot
	terminal.cursorPosition(0, 0)
}

func (terminal *Terminal) deviceStatus(mode int) {
	switch mode {
	case 5:
		terminal.reply([]byte("\x1b[0n"))
	case 6:
		y := terminal.cur.y

		if terminal.modes.origin {
			y -= terminal.top
		}

		terminal.reply(fmt.Appendf(nil, "\x1b[%d;%dR", y+1, terminal.cur.x+1))
	}
}

func (terminal *Terminal) setANSIMode(mode int, on bool) {
	switch mode {
	case ansiIRM:
		terminal.modes.insert = on
	case ansiLNM:
		terminal.modes.newline = on
	}
}

func (terminal *Terminal) setDECMode(mode int, on bool) {
	switch mode {
	case decCKM:
		terminal.modes.cursorKeysApp = on
	case decOM:
		terminal.modes.origin = on
		terminal.cursorPosition(0, 0)
	case decAWM:
		terminal.modes.autowrap = on
	case decTCEM:
		terminal.cursorShow = on
	case decAltScreen, decAltScreen2:
		terminal.setAltScreen(on, false, mode == decAltScreen2)
	case decSaveCursor:
		if on {
			terminal.saveCursor()
		} else {
			terminal.restoreCursor()
		}
	case decAltScreenSav:
		terminal.setAltScreen(on, true, true)
	case mouseX10, mouseClick:
		terminal.setMouse(MouseClick, on)
	case mouseDrag:
		terminal.setMouse(MouseDrag, on)
	case mouseMotion:
		terminal.setMouse(MouseMotion, on)
	case focusEvents:
		terminal.modes.focusEvents = on
	case mouseSGR:
		terminal.modes.mouseSGR = on
	case bracketedPaste:
		terminal.modes.bracketedPaste = on
	}
}

func (terminal *Terminal) setMouse(mouseMode MouseMode, on bool) {
	if on {
		terminal.modes.mouse = mouseMode
		return
	}

	if terminal.modes.mouse == mouseMode {
		terminal.modes.mouse = MouseNone
	}
}

func (terminal *Terminal) setCursorStyle(count int) {
	terminal.cursorSet = count != 0

	switch count {
	case 0, 1:
		terminal.cursorSty, terminal.cursorBlnk = CursorBlock, true
	case 2:
		terminal.cursorSty, terminal.cursorBlnk = CursorBlock, false
	case 3:
		terminal.cursorSty, terminal.cursorBlnk = CursorUnderline, true
	case 4:
		terminal.cursorSty, terminal.cursorBlnk = CursorUnderline, false
	case 5:
		terminal.cursorSty, terminal.cursorBlnk = CursorBar, true
	case 6:
		terminal.cursorSty, terminal.cursorBlnk = CursorBar, false
	}
}

func (terminal *Terminal) softReset() {
	terminal.cursorShow = true
	terminal.modes.insert = false
	terminal.modes.origin = false
	terminal.modes.autowrap = true
	terminal.modes.cursorKeysApp = false
	terminal.modes.keypadApp = false
	terminal.top, terminal.bot = 0, terminal.rows-1
	terminal.cur.pen = Cell{}
	terminal.cur.charsets = [2]charset{}
	terminal.cur.gl = 0
	terminal.saved = [2]cursor{}
}

func (terminal *Terminal) sgr(params *parser.Params) {
	pen := &terminal.cur.pen

	if params.Len() == 0 {
		*pen = Cell{Link: pen.Link}
		return
	}

	for index := 0; index < params.Len(); index++ {
		switch count := params.Raw(index); {
		case count == 0:
			*pen = Cell{Link: pen.Link}
		case count == 1:
			pen.Attr |= AttrBold
		case count == 2:
			pen.Attr |= AttrFaint
		case count == 3:
			pen.Attr |= AttrItalic
		case count == 4:
			pen.Attr &^= AttrDoubleUnderline | AttrCurlyUnderline
			pen.Attr |= underlineStyle(params, index)
			index += countSub(params, index)
		case count == 5 || count == 6:
			pen.Attr |= AttrBlink
		case count == 7:
			pen.Attr |= AttrInverse
		case count == 8:
			pen.Attr |= AttrInvisible
		case count == 9:
			pen.Attr |= AttrStrike
		case count == 21:
			pen.Attr |= AttrDoubleUnderline
		case count == 22:
			pen.Attr &^= AttrBold | AttrFaint
		case count == 23:
			pen.Attr &^= AttrItalic
		case count == 24:
			pen.Attr &^= AttrUnderline | AttrDoubleUnderline | AttrCurlyUnderline
		case count == 25:
			pen.Attr &^= AttrBlink
		case count == 27:
			pen.Attr &^= AttrInverse
		case count == 28:
			pen.Attr &^= AttrInvisible
		case count == 29:
			pen.Attr &^= AttrStrike
		case count >= 30 && count <= 37:
			pen.Fg = Indexed(uint8(count - 30))
		case count == 38:
			color, used := extendedColor(params, index)
			pen.Fg = color
			index += used
		case count == 39:
			pen.Fg = DefaultColor
		case count >= 40 && count <= 47:
			pen.Bg = Indexed(uint8(count - 40))
		case count == 48:
			color, used := extendedColor(params, index)
			pen.Bg = color
			index += used
		case count == 49:
			pen.Bg = DefaultColor
		case count == 58, count == 59:
			if count == 58 {
				_, used := extendedColor(params, index)
				index += used
			}
		case count >= 90 && count <= 97:
			pen.Fg = Indexed(uint8(count - 90 + 8))
		case count >= 100 && count <= 107:
			pen.Bg = Indexed(uint8(count - 100 + 8))
		}
	}
}

func countSub(params *parser.Params, index int) int {
	count := 0

	for params.IsSub(index + count + 1) {
		count++
	}

	return count
}

func underlineStyle(params *parser.Params, index int) Attr {
	if !params.IsSub(index + 1) {
		return AttrUnderline
	}

	switch params.Raw(index + 1) {
	case 0:
		return 0
	case 2:
		return AttrDoubleUnderline
	case 3:
		return AttrCurlyUnderline
	default:
		return AttrUnderline
	}
}

func extendedColor(params *parser.Params, index int) (Color, int) {
	if params.IsSub(index + 1) {
		used := countSub(params, index)

		switch params.Raw(index + 1) {
		case 5:
			return Indexed(uint8(params.Raw(index + 2))), used
		case 2:
			base := index + 2

			if used >= 5 {
				base = index + 3
			}

			return RGB(uint8(params.Raw(base)), uint8(params.Raw(base+1)), uint8(params.Raw(base+2))), used
		}

		return DefaultColor, used
	}

	switch params.Raw(index + 1) {
	case 5:
		return Indexed(uint8(params.Raw(index + 2))), 2
	case 2:
		return RGB(uint8(params.Raw(index+2)), uint8(params.Raw(index+3)), uint8(params.Raw(index+4))), 4
	}

	return DefaultColor, 1
}
