package termview

import (
	"image"
	"image/color"
)

const (
	weightNone   = 0
	weightLight  = 1
	weightHeavy  = 2
	weightDouble = 3
)

var boxLines = map[rune][4]uint8{
	'─': {0, 1, 0, 1}, '━': {0, 2, 0, 2}, '│': {1, 0, 1, 0}, '┃': {2, 0, 2, 0},
	'┄': {0, 1, 0, 1}, '┅': {0, 2, 0, 2}, '┆': {1, 0, 1, 0}, '┇': {2, 0, 2, 0},
	'┈': {0, 1, 0, 1}, '┉': {0, 2, 0, 2}, '┊': {1, 0, 1, 0}, '┋': {2, 0, 2, 0},
	'┌': {0, 1, 1, 0}, '┍': {0, 2, 1, 0}, '┎': {0, 1, 2, 0}, '┏': {0, 2, 2, 0},
	'┐': {0, 0, 1, 1}, '┑': {0, 0, 1, 2}, '┒': {0, 0, 2, 1}, '┓': {0, 0, 2, 2},
	'└': {1, 1, 0, 0}, '┕': {1, 2, 0, 0}, '┖': {2, 1, 0, 0}, '┗': {2, 2, 0, 0},
	'┘': {1, 0, 0, 1}, '┙': {1, 0, 0, 2}, '┚': {2, 0, 0, 1}, '┛': {2, 0, 0, 2},
	'├': {1, 1, 1, 0}, '┝': {1, 2, 1, 0}, '┞': {2, 1, 1, 0}, '┟': {1, 1, 2, 0},
	'┠': {2, 1, 2, 0}, '┡': {2, 2, 1, 0}, '┢': {1, 2, 2, 0}, '┣': {2, 2, 2, 0},
	'┤': {1, 0, 1, 1}, '┥': {1, 0, 1, 2}, '┦': {2, 0, 1, 1}, '┧': {1, 0, 2, 1},
	'┨': {2, 0, 2, 1}, '┩': {2, 0, 1, 2}, '┪': {1, 0, 2, 2}, '┫': {2, 0, 2, 2},
	'┬': {0, 1, 1, 1}, '┭': {0, 1, 1, 2}, '┮': {0, 2, 1, 1}, '┯': {0, 2, 1, 2},
	'┰': {0, 1, 2, 1}, '┱': {0, 1, 2, 2}, '┲': {0, 2, 2, 1}, '┳': {0, 2, 2, 2},
	'┴': {1, 1, 0, 1}, '┵': {1, 1, 0, 2}, '┶': {1, 2, 0, 1}, '┷': {1, 2, 0, 2},
	'┸': {2, 1, 0, 1}, '┹': {2, 1, 0, 2}, '┺': {2, 2, 0, 1}, '┻': {2, 2, 0, 2},
	'┼': {1, 1, 1, 1}, '┽': {1, 1, 1, 2}, '┾': {1, 2, 1, 1}, '┿': {1, 2, 1, 2},
	'╀': {2, 1, 1, 1}, '╁': {1, 1, 2, 1}, '╂': {2, 1, 2, 1}, '╃': {2, 1, 1, 2},
	'╄': {2, 2, 1, 1}, '╅': {1, 1, 2, 2}, '╆': {1, 2, 2, 1}, '╇': {2, 2, 1, 2},
	'╈': {1, 2, 2, 2}, '╉': {2, 1, 2, 2}, '╊': {2, 2, 2, 1}, '╋': {2, 2, 2, 2},
	'╌': {0, 1, 0, 1}, '╍': {0, 2, 0, 2}, '╎': {1, 0, 1, 0}, '╏': {2, 0, 2, 0},
	'═': {0, 3, 0, 3}, '║': {3, 0, 3, 0},
	'╒': {0, 3, 1, 0}, '╓': {0, 1, 3, 0}, '╔': {0, 3, 3, 0},
	'╕': {0, 0, 1, 3}, '╖': {0, 0, 3, 1}, '╗': {0, 0, 3, 3},
	'╘': {1, 3, 0, 0}, '╙': {3, 1, 0, 0}, '╚': {3, 3, 0, 0},
	'╛': {1, 0, 0, 3}, '╜': {3, 0, 0, 1}, '╝': {3, 0, 0, 3},
	'╞': {1, 3, 1, 0}, '╟': {3, 1, 3, 0}, '╠': {3, 3, 3, 0},
	'╡': {1, 0, 1, 3}, '╢': {3, 0, 3, 1}, '╣': {3, 0, 3, 3},
	'╤': {0, 3, 1, 3}, '╥': {0, 1, 3, 1}, '╦': {0, 3, 3, 3},
	'╧': {1, 3, 0, 3}, '╨': {3, 1, 0, 1}, '╩': {3, 3, 0, 3},
	'╪': {1, 3, 1, 3}, '╫': {3, 1, 3, 1}, '╬': {3, 3, 3, 3},
	'╭': {0, 1, 1, 0}, '╮': {0, 0, 1, 1}, '╯': {1, 0, 0, 1}, '╰': {1, 1, 0, 0},
	'╴': {0, 0, 0, 1}, '╵': {1, 0, 0, 0}, '╶': {0, 1, 0, 0}, '╷': {0, 0, 1, 0},
	'╸': {0, 0, 0, 2}, '╹': {2, 0, 0, 0}, '╺': {0, 2, 0, 0}, '╻': {0, 0, 2, 0},
	'╼': {0, 2, 0, 1}, '╽': {1, 0, 2, 0}, '╾': {0, 1, 0, 2}, '╿': {2, 0, 1, 0},
}

const (
	quadUL = 1 << iota
	quadUR
	quadLL
	quadLR
)

var quadrants = map[rune]uint8{
	'▖': quadLL, '▗': quadLR, '▘': quadUL, '▙': quadUL | quadLL | quadLR,
	'▚': quadUL | quadLR, '▛': quadUL | quadUR | quadLL, '▜': quadUL | quadUR | quadLR,
	'▝': quadUR, '▞': quadUR | quadLL, '▟': quadUR | quadLL | quadLR,
}

var shades = map[rune]uint8{'░': 0x40, '▒': 0x80, '▓': 0xc0}

func isBoxRune(letter rune) bool {
	if letter < 0x2500 || letter > 0x259f {
		return false
	}

	if _, ok := boxLines[letter]; ok {
		return true
	}

	return letter >= 0x2580
}

func (view *View) drawBox(fill filler, letter rune, x0 int, tint color.NRGBA) {
	width, height := view.metrics.width, view.metrics.height

	if arms, ok := boxLines[letter]; ok {
		view.drawLines(fill, arms, x0, tint)
		return
	}

	if quadrant, ok := quadrants[letter]; ok {
		hw, hh := width/2, height/2

		if quadrant&quadUL != 0 {
			fill(image.Rect(x0, 0, x0+hw, hh), tint)
		}

		if quadrant&quadUR != 0 {
			fill(image.Rect(x0+hw, 0, x0+width, hh), tint)
		}

		if quadrant&quadLL != 0 {
			fill(image.Rect(x0, hh, x0+hw, height), tint)
		}

		if quadrant&quadLR != 0 {
			fill(image.Rect(x0+hw, hh, x0+width, height), tint)
		}

		return
	}

	if shade, ok := shades[letter]; ok {
		tint.A = uint8(uint16(tint.A) * uint16(shade) / 0xff)
		fill(image.Rect(x0, 0, x0+width, height), tint)
		return
	}

	switch {
	case letter == '▀':
		fill(image.Rect(x0, 0, x0+width, height/2), tint)
	case letter >= '▁' && letter <= '█':
		eighths := int(letter-'▁') + 1
		fill(image.Rect(x0, height-height*eighths/8, x0+width, height), tint)
	case letter >= '▉' && letter <= '▏':
		eighths := 8 - int(letter-'▉') - 1
		fill(image.Rect(x0, 0, x0+width*eighths/8, height), tint)
	case letter == '▐':
		fill(image.Rect(x0+width/2, 0, x0+width, height), tint)
	case letter == '▔':
		fill(image.Rect(x0, 0, x0+width, max(height/8, 1)), tint)
	case letter == '▕':
		fill(image.Rect(x0+width-max(width/8, 1), 0, x0+width, height), tint)
	}
}

func (view *View) drawLines(fill filler, arms [4]uint8, x0 int, tint color.NRGBA) {
	width, height := view.metrics.width, view.metrics.height
	light := max((width+4)/8, 1)
	heavy := light * 2
	gap := light

	thick := func(weight uint8) int {
		if weight == weightHeavy {
			return heavy
		}

		return light
	}

	vExt, hExt := 0, 0

	for index, arm := range arms {
		total := thick(arm) / 2

		if arm == weightDouble {
			total = gap + light
		}

		if arm == weightNone {
			continue
		}

		if index%2 == 0 {
			hExt = max(hExt, total)
		} else {
			vExt = max(vExt, total)
		}
	}

	cx, cy := x0+width/2, height/2
	up, right, down, left := arms[0], arms[1], arms[2], arms[3]

	vertical := func(weight uint8, y0, y1 int) {
		if weight == weightDouble {
			fill(image.Rect(cx-gap-light, y0, cx-gap, y1), tint)
			fill(image.Rect(cx+gap, y0, cx+gap+light, y1), tint)
			return
		}

		total := thick(weight)
		fill(image.Rect(cx-total/2, y0, cx-total/2+total, y1), tint)
	}

	horizontal := func(weight uint8, xa, xb int) {
		if weight == weightDouble {
			fill(image.Rect(xa, cy-gap-light, xb, cy-gap), tint)
			fill(image.Rect(xa, cy+gap, xb, cy+gap+light), tint)
			return
		}

		total := thick(weight)
		fill(image.Rect(xa, cy-total/2, xb, cy-total/2+total), tint)
	}

	if up != weightNone {
		vertical(up, 0, cy+vExt+1)
	}

	if down != weightNone {
		vertical(down, cy-vExt, height)
	}

	if left != weightNone {
		horizontal(left, x0, cx+hExt+1)
	}

	if right != weightNone {
		horizontal(right, cx-hExt, x0+width)
	}
}
