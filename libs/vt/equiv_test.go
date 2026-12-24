package vt

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/northlighthq/vt/parser"
)

type plainHandler struct{ terminal *Terminal }

func (handler plainHandler) Print(letter rune)  { handler.terminal.Print(letter) }
func (handler plainHandler) Execute(value byte) { handler.terminal.Execute(value) }
func (handler plainHandler) CSI(params *parser.Params, inter []byte, final byte) {
	handler.terminal.CSI(params, inter, final)
}
func (handler plainHandler) ESC(inter []byte, final byte) { handler.terminal.ESC(inter, final) }
func (handler plainHandler) OSC(data []byte)              { handler.terminal.OSC(data) }

var streamPieces = []string{
	"hello world ", "x", "\r\n", "\n", "\r", "\t", "\b", "漢字", "😀", "é",
	"\x1b[31m", "\x1b[0m", "\x1b[1;44m", "\x1b[K", "\x1b[2J", "\x1b[H", "\x1b[5;10H", "\x1b[3C", "\x1b[2D",
	"\x1b[4@", "\x1b[2P", "\x1b[L", "\x1b[M", "\x1b[4h", "\x1b[4l", "\x1b(0lqk\x1b(B", "\x1b[?7l", "\x1b[?7h",
	"\x1b[2;8r", "\x1b[r", "\x1bM", "\x1b[?1049h", "\x1b[?1049l", "\x1b]8;;https://example.com\x1b\\",
	"\x1b]8;;\x1b\\", "\x1b[3X", "\x1b[2b",
}

func randomStream(random *rand.Rand, count int) []byte {
	var text strings.Builder

	for range count {
		if random.IntN(3) == 0 {
			text.WriteString(strings.Repeat(string(rune('a'+random.IntN(26))), 1+random.IntN(120)))
			continue
		}

		text.WriteString(streamPieces[random.IntN(len(streamPieces))])
	}

	return []byte(text.String())
}

func dumpState(terminal *Terminal) string {
	var text strings.Builder
	fmt.Fprintf(&text, "size %dx%d cur %+v dropped %d sb %d\n", terminal.cols, terminal.rows, terminal.cur, terminal.sb.dropped, terminal.sb.len())

	for index := range terminal.sb.len() {
		row := terminal.sb.at(index)
		fmt.Fprintf(&text, "sb %v %v\n", row.wrapped, row.cells)
	}

	for _, buf := range []*buffer{terminal.primary, terminal.alt} {
		for _, row := range buf.lines {
			fmt.Fprintf(&text, "ln %v %v\n", row.wrapped, row.cells)
		}
	}

	return text.String()
}

func diffLines(first, second string) string {
	al, bl := strings.Split(first, "\n"), strings.Split(second, "\n")

	for index := range min(len(al), len(bl)) {
		if al[index] != bl[index] {
			return fmt.Sprintf("line %d:\n%s\n%s", index, al[index], bl[index])
		}
	}

	return fmt.Sprintf("lengths %d vs %d", len(al), len(bl))
}

func TestPrintASCIIMatchesPrint(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))

	for index := range 500 {
		cols, rows := 1+random.IntN(90), 1+random.IntN(30)
		fast := New(cols, rows, WithScrollback(50))
		slow := New(cols, rows, WithScrollback(50))
		slow.parser = parser.New(plainHandler{slow})
		data := randomStream(random, 60)

		for len(data) > 0 {
			count := min(len(data), 1+random.IntN(64))
			fast.Write(data[:count])
			slow.Write(data[:count])
			data = data[count:]
		}

		if first, second := dumpState(fast), dumpState(slow); first != second {
			t.Fatalf("case %d (%dx%d): %s", index, cols, rows, diffLines(first, second))
		}
	}
}

func TestReflowMatchesReference(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))

	for index := range 500 {
		cols, rows := 1+random.IntN(90), 1+random.IntN(30)
		sb := random.IntN(80)
		data := randomStream(random, 80)
		fresh := New(cols, rows, WithScrollback(sb))
		ref := New(cols, rows, WithScrollback(sb))
		fresh.Write(data)
		ref.Write(data)

		for range 4 {
			column, rw := 1+random.IntN(90), 1+random.IntN(30)
			fresh.Resize(column, rw)
			ref.resizeOld(column, rw)

			if first, second := dumpState(fresh), dumpState(ref); first != second {
				t.Fatalf("case %d resize to %dx%d: %s", index, column, rw, diffLines(first, second))
			}

			more := randomStream(random, 10)
			fresh.Write(more)
			ref.Write(more)
		}
	}
}
