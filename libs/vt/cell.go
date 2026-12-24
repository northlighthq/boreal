package vt

type Color uint32

type ColorKind uint8

const (
	ColorDefault ColorKind = iota
	ColorIndexed
	ColorRGB
)

const (
	colorKindShift = 24
	colorValueMask = 0x00ffffff
)

const DefaultColor Color = 0

func Indexed(index uint8) Color {
	return Color(uint32(ColorIndexed)<<colorKindShift | uint32(index))
}

func RGB(red, green, value uint8) Color {
	return Color(uint32(ColorRGB)<<colorKindShift | uint32(red)<<16 | uint32(green)<<8 | uint32(value))
}

func (color Color) Kind() ColorKind {
	return ColorKind(color >> colorKindShift)
}

func (color Color) Index() uint8 {
	return uint8(color & colorValueMask)
}

func (color Color) RGB() (red, green, value uint8) {
	return uint8(color >> 16), uint8(color >> 8), uint8(color)
}

type Attr uint16

const (
	AttrBold Attr = 1 << iota
	AttrFaint
	AttrItalic
	AttrUnderline
	AttrBlink
	AttrInverse
	AttrInvisible
	AttrStrike
	AttrDoubleUnderline
	AttrCurlyUnderline
)

type Cell struct {
	Rune rune
	Fg   Color
	Bg   Color
	Attr Attr
	Link uint16
}

const (
	attrWidthShift      = 14
	attrWidthMask  Attr = 3 << attrWidthShift
)

func (cell Cell) Width() uint8 {
	return uint8(cell.Attr >> attrWidthShift)
}

func (cell *Cell) SetWidth(weight uint8) {
	cell.Attr = cell.Attr&^attrWidthMask | Attr(weight)<<attrWidthShift
}

func (cell Cell) Style() Attr {
	return cell.Attr &^ attrWidthMask
}

func blank(bg Color) Cell {
	return Cell{Bg: bg, Attr: 1 << attrWidthShift}
}

type CursorStyle uint8

const (
	CursorBlock CursorStyle = iota
	CursorUnderline
	CursorBar
)

type Cursor struct {
	X, Y    int
	Visible bool
	Style   CursorStyle
	Blink   bool
	Custom  bool
}
