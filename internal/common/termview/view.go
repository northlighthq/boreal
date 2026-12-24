package termview

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/windgatesh/glyphs"
	"github.com/windgatesh/vt"

	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	minTextSize  = unit.Sp(8)
	maxTextSize  = unit.Sp(40)
	blinkTimeout = 30 * time.Second
	resizeDelay  = 100 * time.Millisecond
)

type Backend interface {
	Terminal() *vt.Terminal
	Send(data []byte)
	Resize(cols, rows int)
}

const (
	ActionSplitRight = "split-right"
	ActionSplitDown  = "split-down"
	ActionClosePane  = "close-pane"
)

type Extra struct {
	Item   kit.MenuItem
	Action string
}

type Settings struct {
	TextSize     unit.Sp
	LineHeight   float32
	CursorStyle  vt.CursorStyle
	CursorBlink  bool
	CopyOnSelect bool
	Ligatures    bool
	Highlight    bool
	Touch        bool
}

type metrics struct {
	px            int
	line          float32
	width, height int
	baseline      int
}

type View struct {
	backend Backend
	kit     *kit.Kit
	theme   *theme.Theme
	fonts   *glyphs.Set
	glyphs  *glyphs.Cache

	set     Settings
	colored []vt.Cell
	marks   []Mark
	columns []int
	text    []byte
	found   []finding
	hlAlt   bool
	metrics metrics
	cols    int
	rows    int
	gridOff image.Point

	frame     vt.Frame
	modes     vt.Modes
	offset    int
	snapGen   uint64
	snapped   bool
	pending   image.Point
	pendingAt time.Time
	cache     rowCache
	cursorImg cursorImage
	scrollY   float32

	focused      bool
	wantFocus    bool
	wantKeyboard bool
	touch        touchState
	fling        flingState
	lastInput    time.Time
	blinkStart   time.Time

	sel    selection
	search search
	menu   kit.Menu
	hover  hoverLink

	OnAction  func(action string)
	OnOpenURL func(url string)
	OnFocus   func()
	Extras    func() []Extra
	Expand    func(word string) (string, bool)
	OnPaste   func(text string) bool
	Transform func(text string) string
	Padding   unit.Dp
	spoken    string
	extras    []Extra
	word      []rune

	ConPTY    bool
	Debug     bool
	lastFrame time.Duration
}

func New(backend Backend, ui *kit.Kit, fonts *glyphs.Set, settings Settings) *View {
	view := &View{
		backend:   backend,
		kit:       ui,
		theme:     ui.Th,
		fonts:     fonts,
		wantFocus: true,
	}
	view.SetSettings(settings)
	return view
}

func (view *View) SetSettings(settings Settings) {
	if settings.Highlight != view.set.Highlight {
		view.cache.invalidate()
	}

	if settings.TextSize == 0 {
		settings.TextSize = 13
	}

	if settings.LineHeight == 0 {
		settings.LineHeight = 1.2
	}

	view.set = settings
	view.metrics.px = 0
}

func (view *View) SetTheme(th *theme.Theme) {
	view.theme = th
	view.cache.invalidate()
	view.cursorImg.img = nil
}

func (view *View) Release() {
	view.cache = rowCache{}
	view.cursorImg = cursorImage{}
}

func (view *View) Focus() {
	view.wantFocus = true
}

func (view *View) Focused() bool {
	return view.focused
}

func (view *View) Title() string {
	return view.frame.Title
}

func (view *View) Size() (int, int) {
	return view.cols, view.rows
}

func (view *View) SendText(text string) {
	view.send([]byte(text))
}

func (view *View) OpenSearch() {
	view.search.show()
}

func (view *View) Layout(gtx layout.Context) layout.Dimensions {
	start := time.Now()
	size := gtx.Constraints.Max

	term := view.backend.Terminal()
	view.updateMetrics(gtx)
	view.updateGrid(gtx, size)
	gen := term.Generation()

	if !view.snapped || gen != view.snapGen {
		view.modes = term.Modes()
	}

	view.handleEvents(gtx)
	view.handleMenu(gtx)

	if view.wantFocus {
		gtx.Execute(key.FocusCmd{Tag: view})
		view.wantFocus = false
	}

	view.applyKeyboard(gtx)
	view.applyFling(gtx)

	fresh := !view.snapped || gen != view.snapGen || view.offset != view.frame.Offset

	if fresh {
		term.Snapshot(&view.frame, view.offset)
		view.offset = view.frame.Offset
		view.snapGen, view.snapped = gen, true
	}

	view.search.refresh(view)

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	paint.ColorOp{Color: view.theme.Background}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	event.Op(gtx.Ops, view)
	key.InputHintOp{Tag: view, Hint: view.inputHint()}.Add(gtx.Ops)
	view.describe(gtx, fresh)

	cursor := pointer.CursorText

	if view.hover.active {
		cursor = pointer.CursorPointer
	}

	cursor.Add(gtx.Ops)

	grid := op.Offset(view.gridOff).Push(gtx.Ops)
	view.paintSelection(gtx)
	view.paintSearch(gtx)
	view.paintRows(gtx, fresh)
	view.paintLink(gtx)
	view.paintCursor(gtx)
	grid.Pop()
	view.paintScrollbar(gtx, size)

	if view.search.open {
		view.layoutSearchBar(gtx, size)
	}

	if view.Debug {
		view.paintDebug(gtx, size)
	}

	view.kit.Menu(gtx, &view.menu)
	area.Pop()

	view.scheduleBlink(gtx)
	view.lastFrame = time.Since(start)
	return layout.Dimensions{Size: size}
}

func (view *View) updateMetrics(gtx layout.Context) {
	px := gtx.Sp(view.set.TextSize)

	if px == view.metrics.px && view.set.LineHeight == view.metrics.line && view.glyphs != nil {
		return
	}

	view.glyphs = sharedCache(view.fonts, px, view.set.LineHeight)
	gm := view.glyphs.Metrics()
	view.metrics = metrics{px: px, line: view.set.LineHeight, width: gm.CellW, height: gm.CellH, baseline: gm.Baseline}
	view.cache.invalidate()
	view.cursorImg.img = nil
}

func (view *View) updateGrid(gtx layout.Context, size image.Point) {
	pad := gtx.Dp(view.theme.Chrome.TermPadding)

	if view.Padding > 0 {
		pad = gtx.Dp(view.Padding)
	}

	cols := max((size.X-2*pad)/view.metrics.width, 1)
	rows := max((size.Y-2*pad)/view.metrics.height, 1)
	view.gridOff = image.Pt(pad, pad)

	if cols == view.cols && rows == view.rows {
		view.pendingAt = time.Time{}
		return
	}

	if view.cols != 0 {
		if want := image.Pt(cols, rows); want != view.pending || view.pendingAt.IsZero() {
			view.pending, view.pendingAt = want, gtx.Now
		}

		if due := view.pendingAt.Add(resizeDelay); gtx.Now.Before(due) {
			gtx.Execute(op.InvalidateCmd{At: due})
			return
		}
	}

	view.pendingAt = time.Time{}
	view.cols, view.rows = cols, rows
	view.backend.Resize(cols, rows)
}

func (view *View) zoom(delta unit.Sp) {
	view.set.TextSize = min(max(view.set.TextSize+delta, minTextSize), maxTextSize)
	view.metrics.px = 0
}

const (
	blinkVisible = 520 * time.Millisecond
	blinkFadeOut = 180 * time.Millisecond
	blinkHidden  = 300 * time.Millisecond
	blinkFadeIn  = 180 * time.Millisecond
	blinkCycle   = blinkVisible + blinkFadeOut + blinkHidden + blinkFadeIn
	fadeFrame    = 33 * time.Millisecond
)

func (view *View) cursorAlpha() float32 {
	if !view.blinking() {
		return 1
	}

	wait := time.Since(view.blinkStart) % blinkCycle

	switch {
	case wait < blinkVisible:
		return 1
	case wait < blinkVisible+blinkFadeOut:
		return 1 - smooth(float32(wait-blinkVisible)/float32(blinkFadeOut))
	case wait < blinkVisible+blinkFadeOut+blinkHidden:
		return 0
	default:
		return smooth(float32(wait-blinkVisible-blinkFadeOut-blinkHidden) / float32(blinkFadeIn))
	}
}

func smooth(progress float32) float32 {
	return progress * progress * (3 - 2*progress)
}

func (view *View) blinking() bool {
	blink := view.set.CursorBlink

	if view.frame.Cursor.Custom {
		blink = view.frame.Cursor.Blink
	}

	return blink && view.focused && time.Since(view.lastInput) < blinkTimeout
}

func (view *View) scheduleBlink(gtx layout.Context) {
	if !view.blinking() {
		return
	}

	position := time.Since(view.blinkStart) % blinkCycle
	var wait time.Duration

	switch {
	case position < blinkVisible:
		wait = blinkVisible - position
	case position < blinkVisible+blinkFadeOut:
		wait = fadeFrame
	case position < blinkVisible+blinkFadeOut+blinkHidden:
		wait = blinkVisible + blinkFadeOut + blinkHidden - position
	default:
		wait = fadeFrame
	}

	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(wait)})
}

func (view *View) touchInput() {
	view.lastInput = time.Now()
	view.blinkStart = view.lastInput
}

func (view *View) SetFonts(set *glyphs.Set) {
	if set == nil || set == view.fonts {
		return
	}

	view.fonts = set
	view.glyphs = nil
}

func (view *View) LastInput() time.Time {
	return view.lastInput
}
