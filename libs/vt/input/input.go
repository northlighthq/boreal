package input

import (
	"fmt"
	"strings"

	"github.com/northlighthq/vt"
)

type Key uint8

const (
	KeyNone Key = iota
	KeyEnter
	KeyTab
	KeyBackspace
	KeyEscape
	KeyUp
	KeyDown
	KeyRight
	KeyLeft
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyDelete
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
)

type Mod uint8

const (
	ModShift Mod = 1 << iota
	ModAlt
	ModCtrl
)

const (
	esc        = "\x1b"
	csi        = "\x1b["
	ss3        = "\x1bO"
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

var cursorKeys = map[Key]byte{
	KeyUp: 'A', KeyDown: 'B', KeyRight: 'C', KeyLeft: 'D', KeyHome: 'H', KeyEnd: 'F',
	KeyF1: 'P', KeyF2: 'Q', KeyF3: 'R', KeyF4: 'S',
}

var tildeKeys = map[Key]int{
	KeyInsert: 2, KeyDelete: 3, KeyPageUp: 5, KeyPageDown: 6,
	KeyF5: 15, KeyF6: 17, KeyF7: 18, KeyF8: 19, KeyF9: 20, KeyF10: 21, KeyF11: 23, KeyF12: 24,
}

func modParam(mod Mod) int {
	return 1 + int(mod&(ModShift|ModAlt|ModCtrl))
}

func EncodeKey(key Key, mod Mod, md vt.Modes) []byte {
	if final, ok := cursorKeys[key]; ok {
		return encodeCursorKey(key, final, mod, md)
	}

	if count, ok := tildeKeys[key]; ok {
		if mod == 0 {
			return fmt.Appendf(nil, "%s%d~", csi, count)
		}

		return fmt.Appendf(nil, "%s%d;%d~", csi, count, modParam(mod))
	}

	var out string

	switch key {
	case KeyEnter:
		out = "\r"
	case KeyTab:
		if mod&ModShift != 0 {
			return []byte(csi + "Z")
		}

		out = "\t"
	case KeyBackspace:
		out = "\x7f"

		if mod&ModCtrl != 0 {
			out = "\x08"
		}
	case KeyEscape:
		out = esc
	default:
		return nil
	}

	if mod&ModAlt != 0 {
		out = esc + out
	}

	return []byte(out)
}

func encodeCursorKey(key Key, final byte, mod Mod, md vt.Modes) []byte {
	if mod != 0 {
		return fmt.Appendf(nil, "%s1;%d%c", csi, modParam(mod), final)
	}

	isFn := key >= KeyF1 && key <= KeyF4

	if isFn || md.CursorKeysApp {
		return []byte(ss3 + string(final))
	}

	return []byte(csi + string(final))
}

func EncodeRune(letter rune, mod Mod) []byte {
	text := string(letter)

	if mod&ModCtrl != 0 {
		if char, ok := ctrlByte(letter); ok {
			text = string(char)
		}
	}

	if mod&ModAlt != 0 {
		text = esc + text
	}

	return []byte(text)
}

func ctrlByte(letter rune) (byte, bool) {
	switch {
	case letter >= 'a' && letter <= 'z':
		return byte(letter - 'a' + 1), true
	case letter >= '@' && letter <= '_':
		return byte(letter - '@'), true
	case letter == ' ' || letter == '2':
		return 0, true
	case letter >= '3' && letter <= '7':
		return byte(letter - '3' + 0x1b), true
	case letter == '8' || letter == '?':
		return 0x7f, true
	case letter == '/':
		return 0x1f, true
	}

	return 0, false
}

func EncodePaste(text string, md vt.Modes) []byte {
	text = strings.ReplaceAll(text, "\r\n", "\r")
	text = strings.ReplaceAll(text, "\n", "\r")

	if !md.BracketedPaste {
		return []byte(text)
	}

	text = strings.Map(func(letter rune) rune {
		if letter == 0x1b || (letter >= 0x80 && letter <= 0x9f) {
			return -1
		}

		return letter
	}, text)

	return []byte(pasteStart + text + pasteEnd)
}

func EncodeFocus(focused bool, md vt.Modes) []byte {
	if !md.FocusEvents {
		return nil
	}

	if focused {
		return []byte(csi + "I")
	}

	return []byte(csi + "O")
}

type MouseButton uint8

const (
	MouseLeft MouseButton = iota
	MouseMiddle
	MouseRight
	MouseRelease
	MouseWheelUp   = 64
	MouseWheelDown = 65
)

type MouseAction uint8

const (
	MousePress MouseAction = iota
	MouseUp
	MouseMove
)

const mouseMotionFlag = 32

func EncodeMouse(mouseButton MouseButton, action MouseAction, x, y int, mod Mod, md vt.Modes) []byte {
	switch md.Mouse {
	case vt.MouseNone:
		return nil
	case vt.MouseClick:
		if action == MouseMove {
			return nil
		}
	case vt.MouseDrag:
		if action == MouseMove && mouseButton == MouseRelease {
			return nil
		}
	}

	code := int(mouseButton)

	if action == MouseMove {
		code += mouseMotionFlag
	}

	if mod&ModShift != 0 {
		code += 4
	}

	if mod&ModAlt != 0 {
		code += 8
	}

	if mod&ModCtrl != 0 {
		code += 16
	}

	if md.MouseSGR {
		final := 'M'

		if action == MouseUp {
			final = 'm'
		}

		return fmt.Appendf(nil, "%s<%d;%d;%d%c", csi, code, x+1, y+1, final)
	}

	if action == MouseUp {
		code = int(MouseRelease)
	}

	if x > 222 || y > 222 {
		return nil
	}

	return []byte{0x1b, '[', 'M', byte(32 + code), byte(33 + x), byte(33 + y)}
}
