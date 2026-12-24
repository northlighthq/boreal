package vt

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/northlighthq/vt/parser"
)

const (
	defaultScrollback = 10_000
	tabWidth          = 8
	writeChunk        = 16 * 1024
)

type Option func(*Terminal)

func WithScrollback(count int) Option {
	return func(terminal *Terminal) {
		terminal.sb.max = max(count, 0)
	}
}

func WithReply(fn func([]byte)) Option {
	return func(terminal *Terminal) {
		terminal.reply = fn
	}
}

func WithTitle(fn func(string)) Option {
	return func(terminal *Terminal) {
		terminal.onTitle = fn
	}
}

func WithBell(fn func()) Option {
	return func(terminal *Terminal) {
		terminal.onBell = fn
	}
}

type modes struct {
	autowrap       bool
	insert         bool
	newline        bool
	origin         bool
	cursorKeysApp  bool
	keypadApp      bool
	bracketedPaste bool
	focusEvents    bool
	mouse          MouseMode
	mouseSGR       bool
}

type MouseMode uint8

const (
	MouseNone MouseMode = iota
	MouseClick
	MouseDrag
	MouseMotion
)

type cursor struct {
	x, y        int
	pendingWrap bool
	pen         Cell
	charsets    [2]charset
	gl          int
}

type Terminal struct {
	mu     sync.Mutex
	parser *parser.Parser
	gen    atomic.Uint64

	cols, rows int
	primary    *buffer
	alt        *buffer
	screen     *buffer
	sb         scrollback

	cur        cursor
	saved      [2]cursor
	top, bot   int
	tabs       []bool
	modes      modes
	cursorShow bool
	cursorSty  CursorStyle
	cursorBlnk bool
	cursorSet  bool
	lastRune   rune
	title      string
	widths     map[rune]uint8
	unpacked   []Cell

	reply   func([]byte)
	onTitle func(string)

	links       []string
	linkIDs     map[string]uint16
	cwdHost     string
	cwdPath     string
	onClipboard func(string)
	onBell      func()
}

func New(cols, rows int, opts ...Option) *Terminal {
	cols, rows = max(cols, 1), max(rows, 1)

	terminal := &Terminal{
		cols:  cols,
		rows:  rows,
		sb:    scrollback{max: defaultScrollback},
		reply: func([]byte) {},
	}

	for _, opt := range opts {
		opt(terminal)
	}

	terminal.parser = parser.New(terminal)
	terminal.reset()
	return terminal
}

func (terminal *Terminal) reset() {
	terminal.primary = newBuffer(terminal.cols, terminal.rows)
	terminal.alt = newBuffer(terminal.cols, terminal.rows)
	terminal.screen = terminal.primary
	terminal.cur = cursor{}
	terminal.saved = [2]cursor{}
	terminal.top, terminal.bot = 0, terminal.rows-1
	terminal.modes = modes{autowrap: true}
	terminal.cursorShow = true
	terminal.cursorSty = CursorBlock
	terminal.cursorBlnk = false
	terminal.cursorSet = false
	terminal.resetTabs()
}

func (terminal *Terminal) resetTabs() {
	terminal.tabs = make([]bool, terminal.cols)

	for index := tabWidth; index < terminal.cols; index += tabWidth {
		terminal.tabs[index] = true
	}
}

func (terminal *Terminal) Write(data []byte) (int, error) {
	for rest := data; len(rest) > 0; {
		count := min(len(rest), writeChunk)
		err := terminal.feed(rest[:count])
		terminal.gen.Add(1)

		if err != nil {
			return len(data) - len(rest), err
		}

		rest = rest[count:]
	}

	return len(data), nil
}

func (terminal *Terminal) feed(data []byte) (err error) {
	terminal.mu.Lock()

	defer func() {
		if cause := recover(); cause != nil {
			terminal.parser = parser.New(terminal)
			terminal.reset()
			err = fmt.Errorf("vt: %v", cause)
		}

		terminal.mu.Unlock()
	}()

	terminal.parser.Feed(data)
	return nil
}

func (terminal *Terminal) Generation() uint64 {
	return terminal.gen.Load()
}

func (terminal *Terminal) Size() (cols, rows int) {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()

	return terminal.cols, terminal.rows
}

func (terminal *Terminal) Resize(cols, rows int) {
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

		terminal.reflow(cols, rows, cur)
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

func (terminal *Terminal) resizeBuffer(buffer *buffer, cols, rows int, isPrimary bool) {
	active := buffer == terminal.screen

	for index := range buffer.lines {
		buffer.lines[index].resize(cols)
	}

	if rows < len(buffer.lines) {
		shift := 0

		if active {
			shift = max(terminal.cur.y-rows+1, 0)
		}

		for index := 0; index < shift; index++ {
			if isPrimary {
				terminal.sb.push(buffer.lines[index])
			}
		}

		buffer.lines = buffer.lines[shift : shift+rows]

		if active {
			terminal.cur.y -= shift
		}

		return
	}

	for len(buffer.lines) < rows {
		if isPrimary && active {
			if row, ok := terminal.sb.pop(); ok {
				row.resize(cols)
				buffer.lines = append([]line{row}, buffer.lines...)
				terminal.cur.y++
				continue
			}
		}

		buffer.lines = append(buffer.lines, newLine(cols, DefaultColor))
	}
}

type Frame struct {
	Cols, Rows int
	Cells      []Cell
	Cursor     Cursor
	Title      string
	Scrollback int
	Offset     int
	TopLine    int
	AltScreen  bool
}

func (frame *Frame) Row(y int) []Cell {
	return frame.Cells[y*frame.Cols : (y+1)*frame.Cols]
}

func (terminal *Terminal) Snapshot(frame *Frame, offset int) {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()

	sbLen := 0

	if terminal.screen == terminal.primary {
		sbLen = terminal.sb.len()
	}

	offset = min(max(offset, 0), sbLen)

	frame.Cols, frame.Rows = terminal.cols, terminal.rows
	frame.Title = terminal.title
	frame.Scrollback = sbLen
	frame.Offset = offset
	frame.TopLine = terminal.sb.dropped + sbLen - offset
	frame.AltScreen = terminal.screen == terminal.alt

	count := terminal.cols * terminal.rows

	if cap(frame.Cells) < count {
		frame.Cells = make([]Cell, count)
	}

	frame.Cells = frame.Cells[:count]

	for y := 0; y < terminal.rows; y++ {
		var src []Cell
		idx := y - offset

		if idx < 0 {
			terminal.unpacked = terminal.sb.unpackInto(terminal.unpacked, sbLen+idx).cells
			src = terminal.unpacked
		} else {
			src = terminal.screen.lines[idx].cells
		}

		dst := frame.Row(y)
		count := copy(dst, src)

		for x := count; x < len(dst); x++ {
			dst[x] = blank(DefaultColor)
		}
	}

	frame.Cursor = Cursor{
		X:       terminal.cur.x,
		Y:       terminal.cur.y + offset,
		Visible: terminal.cursorShow && terminal.cur.y+offset < terminal.rows,
		Style:   terminal.cursorSty,
		Blink:   terminal.cursorBlnk,
		Custom:  terminal.cursorSet,
	}
}

func (terminal *Terminal) Title() string {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()

	return terminal.title
}

type Modes struct {
	CursorKeysApp  bool
	KeypadApp      bool
	BracketedPaste bool
	FocusEvents    bool
	Mouse          MouseMode
	MouseSGR       bool
	AltScreen      bool
}

func (terminal *Terminal) Modes() Modes {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()

	return Modes{
		CursorKeysApp:  terminal.modes.cursorKeysApp,
		KeypadApp:      terminal.modes.keypadApp,
		BracketedPaste: terminal.modes.bracketedPaste,
		FocusEvents:    terminal.modes.focusEvents,
		Mouse:          terminal.modes.mouse,
		MouseSGR:       terminal.modes.mouseSGR,
		AltScreen:      terminal.screen == terminal.alt,
	}
}
