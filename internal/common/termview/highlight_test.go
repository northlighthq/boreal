package termview

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/northlighthq/vt"
)

func (v *View) highlightOld(cells []vt.Cell) []vt.Cell {
	if !v.set.Highlight || v.frame.AltScreen {
		return cells
	}

	var text strings.Builder
	var columns []int
	hasPlain := false

	for column, cell := range cells {
		letter := cell.Rune

		if letter == 0 {
			letter = ' '
		}

		if letter > ' ' && plain(cell) {
			hasPlain = true
		}

		text.WriteRune(letter)

		for len(columns) < text.Len() {
			columns = append(columns, column)
		}
	}

	columns = append(columns, len(cells))

	if !hasPlain {
		return cells
	}

	out := slices.Clone(cells)

	for _, found := range referenceFindings(text.String()) {
		for column := columns[found.start]; column < columns[found.end]; column++ {
			if plain(out[column]) {
				out[column].Fg = found.color
			}
		}
	}

	return out
}

func TestHighlightMatchesReference(t *testing.T) {
	words := []string{"error", "ok", "https://example.com/a", "10.0.0.1:22", "2026-11-03", "12:30:00", "/var/log/syslog", "~/src/app", "warning", "timed out", "x", "=", ":", "漢字", "failed", "running"}
	r := rand.New(rand.NewPCG(5, 6))
	v := &View{set: Settings{Highlight: true}}
	ref := &View{set: Settings{Highlight: true}}

	for range 3000 {
		var parts []string

		for range r.IntN(8) {
			parts = append(parts, words[r.IntN(len(words))])
		}

		text := strings.Join(parts, strings.Repeat(" ", 1+r.IntN(2)))
		term := vt.New(80, 1)
		term.Write([]byte(text))
		var f vt.Frame
		term.Snapshot(&f, 0)
		row := f.Row(0)

		got := slices.Clone(v.highlight(row))
		want := ref.highlightOld(row)

		if !slices.Equal(got, want) {
			t.Fatalf("%q highlighted differently", text)
		}
	}
}
