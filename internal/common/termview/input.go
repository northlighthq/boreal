package termview

import (
	"image"
	"io"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"github.com/northlighthq/vt"
	"github.com/northlighthq/vt/input"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/common/kit"
)

const (
	mimeText       = "application/text"
	scrollMax      = 1 << 20
	altScrollLines = 3
	multiClick     = 450 * time.Millisecond
	wordBack       = "\x1b\x7f"
	wordForward    = "\x1bd"
)

const allMods = key.ModCtrl | key.ModShift | key.ModAlt | key.ModSuper

var specialKeys = map[key.Name]input.Key{
	key.NameReturn:         input.KeyEnter,
	key.NameEnter:          input.KeyEnter,
	key.NameTab:            input.KeyTab,
	key.NameDeleteBackward: input.KeyBackspace,
	key.NameEscape:         input.KeyEscape,
	key.NameUpArrow:        input.KeyUp,
	key.NameDownArrow:      input.KeyDown,
	key.NameRightArrow:     input.KeyRight,
	key.NameLeftArrow:      input.KeyLeft,
	key.NameHome:           input.KeyHome,
	key.NameEnd:            input.KeyEnd,
	key.NamePageUp:         input.KeyPageUp,
	key.NamePageDown:       input.KeyPageDown,
	key.NameDeleteForward:  input.KeyDelete,
	"Insert":               input.KeyInsert,
	key.NameF1:             input.KeyF1,
	key.NameF2:             input.KeyF2,
	key.NameF3:             input.KeyF3,
	key.NameF4:             input.KeyF4,
	key.NameF5:             input.KeyF5,
	key.NameF6:             input.KeyF6,
	key.NameF7:             input.KeyF7,
	key.NameF8:             input.KeyF8,
	key.NameF9:             input.KeyF9,
	key.NameF10:            input.KeyF10,
	key.NameF11:            input.KeyF11,
	key.NameF12:            input.KeyF12,
}

const (
	menuCopy = iota
	menuPaste
	menuSelectAll
	menuSep1
	menuFind
	menuClear
	menuSep2
	menuSplitRight
	menuSplitDown
	menuSep3
	menuClose
	menuExtras
)

var commandKeys = []key.Name{"C", "V", "F", "A", "+", "=", "-", "0", key.NameHome, key.NameEnd}

func (view *View) filters() []event.Filter {
	filters := []event.Filter{
		key.FocusFilter{Target: view},
		transfer.TargetFilter{Target: view, Type: mimeText},
		pointer.Filter{
			Target:  view,
			Kinds:   pointer.Press | pointer.Release | pointer.Drag | pointer.Move | pointer.Scroll | pointer.Leave | pointer.Cancel,
			ScrollY: pointer.ScrollRange{Min: -scrollMax, Max: scrollMax},
		},
		key.Filter{Focus: view, Name: key.NameTab, Optional: allMods},
		key.Filter{Focus: view, Name: "", Optional: allMods},
	}

	if keys.Command != 0 {
		for _, name := range commandKeys {
			filters = append(filters, key.Filter{Focus: view, Name: name, Required: keys.Command, Optional: key.ModShift})
		}
	}

	return filters
}

func (view *View) handleEvents(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(view.filters()...)

		if !ok {
			return
		}

		switch value := ev.(type) {
		case key.FocusEvent:
			view.focused = value.Focus
			view.touchInput()

			if value.Focus && view.OnFocus != nil {
				view.OnFocus()
			}

			view.backend.Send(input.EncodeFocus(value.Focus, view.modes))
		case key.EditEvent:
			view.typeText(value.Text)
		case key.Event:
			if value.State == key.Press {
				view.handleKey(gtx, value)
			}

			view.updateHoverMods(value.Modifiers)
		case pointer.Event:
			view.handlePointer(gtx, value)
		case transfer.DataEvent:
			view.paste(value)
		}
	}
}

func (view *View) handleKey(gtx layout.Context, keyEvent key.Event) {
	if view.shortcut(gtx, keyEvent) {
		return
	}

	if view.trackKey(keyEvent) {
		return
	}

	if seq, ok := view.wordKey(keyEvent); ok {
		view.send([]byte(seq))
		return
	}

	mods := toMod(keyEvent.Modifiers)

	if specialKey, ok := specialKeys[keyEvent.Name]; ok {
		view.send(input.EncodeKey(specialKey, mods, view.modes))
		return
	}

	ctrl := keyEvent.Modifiers.Contain(key.ModCtrl)
	alt := keyEvent.Modifiers.Contain(key.ModAlt)

	if ctrl == alt {
		return
	}

	letter, ok := keyRune(keyEvent)

	if !ok {
		return
	}

	view.send(input.EncodeRune(letter, mods))
}

func (view *View) shortcut(gtx layout.Context, keyEvent key.Event) bool {
	modifiers := keyEvent.Modifiers
	ctrl := modifiers.Contain(key.ModCtrl)
	shift := modifiers.Contain(key.ModShift)
	ctrlShift := ctrl && shift

	if keys.Command != 0 && modifiers.Contain(keys.Command) {
		ctrl, shift, ctrlShift = true, false, true
	}

	switch {
	case ctrlShift && keyEvent.Name == "C":
		view.copySelection(gtx)
	case ctrl && !shift && keyEvent.Name == "C" && view.sel.active:
		view.copySelection(gtx)
		view.sel.clear()
	case ctrlShift && keyEvent.Name == "V", shift && keyEvent.Name == "Insert":
		gtx.Execute(clipboard.ReadCmd{Tag: view})
	case ctrlShift && keyEvent.Name == "F":
		view.search.show()
	case ctrlShift && keyEvent.Name == "A":
		view.selectAll()
	case shift && !ctrl && keyEvent.Name == key.NamePageUp:
		view.offset += view.rows - 1
	case shift && !ctrl && keyEvent.Name == key.NamePageDown:
		view.offset = max(view.offset-(view.rows-1), 0)
	case ctrlShift && keyEvent.Name == key.NameHome:
		view.offset = view.frame.Scrollback
	case ctrlShift && keyEvent.Name == key.NameEnd:
		view.offset = 0
	case ctrl && (keyEvent.Name == "+" || keyEvent.Name == "="):
		view.zoom(1)
	case ctrl && keyEvent.Name == "-":
		view.zoom(-1)
	case ctrl && keyEvent.Name == "0":
		view.set.TextSize = 13
		view.metrics.px = 0
	case ctrlShift && keyEvent.Name == key.NameF12:
		view.Debug = !view.Debug
	default:
		return false
	}

	return true
}

func (view *View) wordKey(keyEvent key.Event) (string, bool) {
	if keyEvent.Modifiers != key.ModCtrl || view.ConPTY || view.modes.AltScreen {
		return "", false
	}

	switch keyEvent.Name {
	case key.NameDeleteBackward:
		return wordBack, true
	case key.NameDeleteForward:
		return wordForward, true
	}

	return "", false
}

func keyRune(keyEvent key.Event) (rune, bool) {
	name := string(keyEvent.Name)

	if keyEvent.Name == key.NameSpace {
		return ' ', true
	}

	rs := []rune(name)

	if len(rs) != 1 {
		return 0, false
	}

	letter := rs[0]

	if !keyEvent.Modifiers.Contain(key.ModShift) {
		letter = []rune(strings.ToLower(name))[0]
	}

	return letter, true
}

func toMod(modifiers key.Modifiers) input.Mod {
	var out input.Mod

	if modifiers.Contain(key.ModShift) {
		out |= input.ModShift
	}

	if modifiers.Contain(key.ModAlt) {
		out |= input.ModAlt
	}

	if modifiers.Contain(key.ModCtrl) {
		out |= input.ModCtrl
	}

	return out
}

func (view *View) cellAt(point f32.Point) (x, y int) {
	px := int(point.X) - view.gridOff.X
	py := int(point.Y) - view.gridOff.Y
	x = min(max(px/view.metrics.width, 0), max(view.frame.Cols-1, 0))
	y = py / view.metrics.height

	if py < 0 {
		y = -1
	}

	return x, y
}

func (view *View) posAt(point f32.Point) vt.Pos {
	x, y := view.cellAt(point)
	y = min(max(y, 0), view.frame.Rows-1)
	return vt.Pos{Line: view.frame.TopLine + y, Col: x}
}

func (view *View) reporting(modifiers key.Modifiers) bool {
	return view.modes.Mouse != vt.MouseNone && !modifiers.Contain(key.ModShift)
}

func (view *View) handlePointer(gtx layout.Context, pointerEvent pointer.Event) {
	if view.handleTouch(gtx, pointerEvent) {
		return
	}

	switch pointerEvent.Kind {
	case pointer.Press:
		view.wantFocus = true
		view.touchInput()

		if pointerEvent.Buttons.Contain(pointer.ButtonSecondary) && !view.reporting(pointerEvent.Modifiers) {
			view.openMenu(pointerEvent.Position.Round())
			return
		}

		if view.reporting(pointerEvent.Modifiers) {
			view.reportMouse(pointerEvent, input.MousePress)
			return
		}

		if pointerEvent.Modifiers.Contain(keys.Link) && view.hover.active {
			if view.OnOpenURL != nil {
				view.OnOpenURL(view.hover.url)
			}

			return
		}

		if pointerEvent.Buttons.Contain(pointer.ButtonPrimary) {
			view.pressSelection(pointerEvent)
		}

	case pointer.Drag:
		if view.reporting(pointerEvent.Modifiers) {
			view.reportMouse(pointerEvent, input.MouseMove)
			return
		}

		view.dragSelection(pointerEvent)

	case pointer.Release:
		if view.reporting(pointerEvent.Modifiers) {
			view.reportMouse(pointerEvent, input.MouseUp)
			return
		}

		if view.sel.dragging {
			view.sel.dragging = false

			if view.set.CopyOnSelect && view.sel.active {
				view.copySelection(gtx)
			}
		}

	case pointer.Move:
		view.updateHover(pointerEvent.Position, pointerEvent.Modifiers)

		if view.modes.Mouse == vt.MouseMotion && !pointerEvent.Modifiers.Contain(key.ModShift) {
			view.reportMouse(pointerEvent, input.MouseMove)
		}

	case pointer.Leave:
		view.hover = hoverLink{}

	case pointer.Scroll:
		view.scroll(pointerEvent)
	}
}

func (view *View) reportMouse(pointerEvent pointer.Event, action input.MouseAction) {
	x, y := view.cellAt(pointerEvent.Position)

	if y < 0 || y >= view.frame.Rows {
		return
	}

	mouseButton := input.MouseLeft

	switch {
	case pointerEvent.Buttons.Contain(pointer.ButtonSecondary):
		mouseButton = input.MouseRight
	case pointerEvent.Buttons.Contain(pointer.ButtonTertiary):
		mouseButton = input.MouseMiddle
	case action == input.MouseMove && pointerEvent.Buttons == 0:
		mouseButton = input.MouseRelease
	}

	view.backend.Send(input.EncodeMouse(mouseButton, action, x, y, toMod(pointerEvent.Modifiers), view.modes))
}

func (view *View) scroll(pointerEvent pointer.Event) {
	view.scrollY += pointerEvent.Scroll.Y
	lines := int(view.scrollY / float32(view.metrics.height))

	if lines == 0 {
		return
	}

	view.scrollY -= float32(lines * view.metrics.height)

	if !view.modes.AltScreen && !view.reporting(pointerEvent.Modifiers) {
		view.offset = max(view.offset-lines, 0)
		return
	}

	up := lines < 0
	count := min(abs(lines), 10)

	if view.reporting(pointerEvent.Modifiers) {
		x, y := view.cellAt(pointerEvent.Position)
		mouseButton := input.MouseButton(input.MouseWheelDown)

		if up {
			mouseButton = input.MouseWheelUp
		}

		for range count {
			view.backend.Send(input.EncodeMouse(mouseButton, input.MousePress, x, max(y, 0), 0, view.modes))
		}

		return
	}

	kind := input.KeyDown

	if up {
		kind = input.KeyUp
	}

	for range count * altScrollLines {
		view.backend.Send(input.EncodeKey(kind, 0, view.modes))
	}
}

func abs(count int) int {
	if count < 0 {
		return -count
	}

	return count
}

func (view *View) paste(dataEvent transfer.DataEvent) {
	reader := dataEvent.Open()
	defer reader.Close()

	data, err := io.ReadAll(reader)

	if err != nil || len(data) == 0 {
		return
	}

	if view.OnPaste != nil && view.OnPaste(string(data)) {
		return
	}

	view.Paste(string(data))
}

func (view *View) Paste(text string) {
	view.word = view.word[:0]
	view.send(input.EncodePaste(text, view.modes))
}

func (view *View) send(data []byte) {
	if len(data) == 0 {
		return
	}

	view.offset = 0
	view.fling = flingState{}
	view.sel.clear()
	view.touchInput()
	view.backend.Send(data)
}

func (view *View) copySelection(gtx layout.Context) {
	if !view.sel.active {
		return
	}

	first, second := view.sel.bounds()
	text := view.backend.Terminal().TextRange(first, second)

	if text == "" {
		return
	}

	gtx.Execute(clipboard.WriteCmd{Type: mimeText, Data: io.NopCloser(strings.NewReader(text))})
}

func (view *View) VisibleText() string {
	frame := &view.frame
	first := frame.TopLine
	last := frame.TopLine + frame.Rows - 1
	text := view.backend.Terminal().TextRange(vt.Pos{Line: first}, vt.Pos{Line: last, Col: frame.Cols - 1})
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " \t\x00")
	}

	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func (view *View) selectAll() {
	frame := &view.frame
	first := frame.TopLine + frame.Offset - frame.Scrollback
	last := frame.TopLine + frame.Offset + frame.Rows - 1
	view.sel = selection{active: true, anchor: vt.Pos{Line: first}, head: vt.Pos{Line: last, Col: frame.Cols - 1}}
}

func (view *View) openMenu(at image.Point) {
	items := []kit.MenuItem{
		menuCopy:       {Label: "Copy", Icon: icons.Copy, Shortcut: "Ctrl+Shift+C", Disabled: !view.sel.active},
		menuPaste:      {Label: "Paste", Icon: icons.Paste, Shortcut: "Ctrl+Shift+V"},
		menuSelectAll:  {Label: "Select all", Shortcut: "Ctrl+Shift+A"},
		menuSep1:       kit.Separator(),
		menuFind:       {Label: "Search…", Icon: icons.Search, Shortcut: "Ctrl+Shift+F"},
		menuClear:      {Label: "Clear buffer"},
		menuSep2:       kit.Separator(),
		menuSplitRight: {Label: "Split right", Icon: icons.SplitRight, Shortcut: "Alt+Shift+="},
		menuSplitDown:  {Label: "Split down", Icon: icons.SplitDown, Shortcut: "Alt+Shift+-"},
		menuSep3:       kit.Separator(),
		menuClose:      {Label: "Close panel", Icon: icons.Close, Shortcut: "Ctrl+Shift+W"},
	}

	view.extras = nil

	if view.Extras != nil {
		view.extras = view.Extras()
	}

	if len(view.extras) > 0 {
		items = append(items, kit.Separator())

		for _, extra := range view.extras {
			items = append(items, extra.Item)
		}
	}

	view.menu.Open(items, at)
}

func (view *View) handleMenu(gtx layout.Context) {
	index, ok := view.menu.Chosen()

	if !ok {
		return
	}

	view.wantFocus = true

	switch index {
	case menuCopy:
		view.copySelection(gtx)
	case menuPaste:
		gtx.Execute(clipboard.ReadCmd{Tag: view})
	case menuSelectAll:
		view.selectAll()
	case menuFind:
		view.search.show()
	case menuClear:
		view.backend.Terminal().Clear()
		view.backend.Send([]byte{0x0c})
	case menuSplitRight:
		view.action(ActionSplitRight)
	case menuSplitDown:
		view.action(ActionSplitDown)
	case menuClose:
		view.action(ActionClosePane)
	default:
		if next := index - menuExtras - 1; next >= 0 && next < len(view.extras) {
			view.action(view.extras[next].Action)
		}
	}
}

func (view *View) action(address string) {
	if view.OnAction != nil {
		view.OnAction(address)
	}
}
