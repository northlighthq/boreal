package termview

import (
	"strings"

	"github.com/go-text/typesetting/font"
	"github.com/northlighthq/vt"
)

const ligatureChars = `-=<>!&|:/*.+~#%?^$@_[]{};w`

func ligatable(cell vt.Cell) bool {
	return cell.Width() == 1 && cell.Rune > ' ' && cell.Rune < 0x7f && !isBoxRune(cell.Rune)
}

func (view *View) ligatures(cells []vt.Cell) []font.GID {
	if !view.set.Ligatures {
		return nil
	}

	var out []font.GID

	for x := 0; x < len(cells); {
		if !ligatable(cells[x]) {
			x++
			continue
		}

		start := x
		style := cellStyle(cells[x])
		fg, _ := view.colors(cells[x])
		candidate := false

		for x < len(cells) && ligatable(cells[x]) && cellStyle(cells[x]) == style {
			if tint, _ := view.colors(cells[x]); tint != fg {
				break
			}

			candidate = candidate || strings.ContainsRune(ligatureChars, cells[x].Rune)
			x++
		}

		if !candidate || x-start < 2 {
			continue
		}

		runes := make([]rune, x-start)

		for index := range runes {
			runes[index] = cells[start+index].Rune
		}

		gids := view.glyphs.Ligatures(runes, style)

		if gids == nil {
			continue
		}

		if out == nil {
			out = make([]font.GID, len(cells))
		}

		copy(out[start:], gids)
	}

	return out
}
