package vt

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPackedLinesKeepEveryCell(t *testing.T) {
	random := rand.New(rand.NewPCG(9, 9))
	letters := []rune{0, ' ', 'a', '漢', '😀', 0xfffd}

	for range 20_000 {
		cells := make([]Cell, random.IntN(12))

		for index := range cells {
			cells[index] = Cell{
				Rune: letters[random.IntN(len(letters))],
				Fg:   Color(random.IntN(2)) << colorKindShift,
				Bg:   Color(random.IntN(2)) << colorKindShift,
				Attr: Attr(random.IntN(2)),
				Link: uint16(random.IntN(2)),
			}
			cells[index].SetWidth(uint8(random.IntN(3)))
		}

		source := line{cells: cells, wrapped: random.IntN(2) == 0}
		want := cells[:trimmedLen(source)]
		got := packedLine(appendPacked(nil, source)).unpack(nil)

		if got.wrapped != source.wrapped || !slices.Equal(got.cells, want) {
			t.Fatalf("got %+v, want %v wrapped %v", got, want, source.wrapped)
		}
	}
}
