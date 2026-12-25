package bridge

import (
	"encoding/binary"
	"image/color"

	"github.com/windgatesh/vt"

	"github.com/windgatesh/windgate/internal/common/theme"
)

const (
	headerWords = 16
	cellBytes   = 16
	faintAlpha  = 0x99
	brightStart = 8
)

const (
	flagCursorVisible = 1 << iota
	flagAltScreen
	flagMouse
	flagCursorBlink
	flagCursorCustom
)

func (bridge *Bridge) Frame(id string, offset int) []byte {
	return bridge.render(id, offset, bridge.palette())
}

func (bridge *Bridge) Preview(id string) []byte {
	colors := bridge.palette()

	if !colors.Dark {
		colors = bridge.night
	}

	return bridge.render(id, 0, colors)
}

func (bridge *Bridge) palette() *theme.Theme {
	bridge.mu.Lock()
	defer bridge.mu.Unlock()
	return bridge.colors
}

func (bridge *Bridge) render(id string, offset int, colors *theme.Theme) []byte {
	current, err := bridge.find(id)

	if err != nil {
		return nil
	}

	current.dirty.Store(false)
	terminal := current.sess.Terminal()
	terminal.Snapshot(&current.frame, offset)
	current.encoded = encodeFrame(current.encoded[:0], &current.frame, terminal.Modes(), colors)
	return current.encoded
}

func encodeFrame(out []byte, frame *vt.Frame, modes vt.Modes, colors *theme.Theme) []byte {
	header := [headerWords]uint32{
		uint32(frame.Cols), uint32(frame.Rows),
		uint32(int32(frame.Cursor.X)), uint32(int32(frame.Cursor.Y)),
		uint32(frame.Cursor.Style), frameFlags(frame, modes),
		uint32(frame.Scrollback), uint32(frame.Offset), uint32(int32(frame.TopLine)),
		pack(colors.Foreground), pack(colors.Background), pack(colors.Cursor), pack(colors.CursorText), pack(colors.TermSelect),
	}

	for _, word := range header {
		out = binary.LittleEndian.AppendUint32(out, word)
	}

	for index := range frame.Cols * frame.Rows {
		cell := frame.Cells[index]
		ink, fill := cellColors(cell, colors)
		out = binary.LittleEndian.AppendUint32(out, uint32(cell.Rune))
		out = binary.LittleEndian.AppendUint32(out, pack(ink))
		out = binary.LittleEndian.AppendUint32(out, pack(fill))
		out = binary.LittleEndian.AppendUint16(out, uint16(cell.Style()))
		out = append(out, cell.Width(), 0)
	}

	return out
}

func frameFlags(frame *vt.Frame, modes vt.Modes) uint32 {
	var flags uint32

	for flag, on := range map[uint32]bool{
		flagCursorVisible: frame.Cursor.Visible,
		flagAltScreen:     frame.AltScreen,
		flagMouse:         modes.Mouse != vt.MouseNone,
		flagCursorBlink:   frame.Cursor.Blink,
		flagCursorCustom:  frame.Cursor.Custom,
	} {
		if on {
			flags |= flag
		}
	}

	return flags
}

func cellColors(cell vt.Cell, colors *theme.Theme) (ink, fill color.NRGBA) {
	foreground := cell.Fg

	if cell.Attr&vt.AttrBold != 0 && foreground.Kind() == vt.ColorIndexed && foreground.Index() < brightStart {
		foreground = vt.Indexed(foreground.Index() + brightStart)
	}

	ink, fill = colors.Color(foreground, true), colors.Color(cell.Bg, false)

	if cell.Attr&vt.AttrInverse != 0 {
		ink, fill = fill, ink
	}

	if cell.Attr&vt.AttrFaint != 0 {
		ink.A = faintAlpha
	}

	if cell.Attr&vt.AttrInvisible != 0 {
		ink = fill
	}

	return ink, fill
}
