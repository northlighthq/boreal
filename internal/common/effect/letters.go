package effect

import (
	"image"
	"image/color"
	"math"

	"gioui.org/op"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
)

const (
	maxLetters = 60
	lastSimple = 0x24f
	hashLetter = 73856093
	hashStep   = 19349663
	hashMix    = 0x45d9f3b
)

type painter func(gtx Context, text string, tint color.NRGBA) Dimensions

type letter struct {
	text     string
	from, to int
}

func split(gtx Context, name string, width int, draw painter) ([]letter, bool) {
	runes := []rune(name)

	if len(runes) == 0 || len(runes) > maxLetters {
		return nil, false
	}

	for _, letter := range runes {
		if letter > lastSimple {
			return nil, false
		}
	}

	out := make([]letter, len(runes))
	from := 0

	for index, char := range runes {
		to := measure(gtx, string(runes[:index+1]), draw)

		if to > width {
			return nil, false
		}

		out[index] = letter{text: string(char), from: from, to: to}
		from = to
	}

	return out, true
}

func measure(gtx Context, text string, draw painter) int {
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = math.MaxInt16
	rec := op.Record(gtx.Ops)
	dims := draw(gtx, text, color.NRGBA{})
	rec.Stop()
	return dims.Size.X
}

func (row Row) letters(gtx Context, th *theme.Theme, name string, all []letter, size image.Point, draw painter) {
	front := row.Shown * float32(len(all))

	switch row.Style {
	case config.UploadType:
		typed(gtx, th, name, all, int(front), size, draw)
	case config.UploadDecode:
		decoded(gtx, th, name, all, int(front), size, draw)
	case config.UploadWave:
		waved(gtx, th, all, front, draw)
	}
}

func typed(gtx Context, th *theme.Theme, name string, all []letter, count int, size image.Point, draw painter) {
	from := all[min(count, len(all)-1)].from
	to := from + gtx.Dp(cursorWidth)
	window(gtx, 0, from, size.Y, 1, func(gtx Context) { draw(gtx, name, th.Text) })
	window(gtx, to, size.X, size.Y, 1, func(gtx Context) { draw(gtx, name, th.TextFaint) })
	kit.Rect(gtx, image.Rect(from, 1, to, size.Y-1), strong(th))
}

func decoded(gtx Context, th *theme.Theme, name string, all []letter, count int, size image.Point, draw painter) {
	count = min(count, len(all)-1)
	window(gtx, 0, all[count].from, size.Y, 1, func(gtx Context) { draw(gtx, name, th.Text) })
	step := gtx.Now.UnixNano() / int64(noiseStep)

	for index, one := range all[count:] {
		glyph, width := noiseFor(gtx, index+count, step, one.to-one.from, draw)
		off := op.Offset(image.Pt((one.from+one.to-width)/2, 0)).Push(gtx.Ops)
		draw(gtx, glyph, th.TextFaint)
		off.Pop()
	}

	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(noiseStep)})
}

func noiseFor(gtx Context, index int, step int64, room int, draw painter) (string, int) {
	first := noiseAt(index, step)

	for index := range len(noise) {
		at := (first + index) % len(noise)
		glyph := noise[at : at+1]

		if width := measure(gtx, glyph, draw); width <= room+gtx.Dp(1) {
			return glyph, width
		}
	}

	return "", 0
}

func noiseAt(index int, step int64) int {
	mixed := uint32(index+1)*hashLetter ^ uint32(step)*hashStep
	mixed = (mixed>>16 ^ mixed) * hashMix
	return int((mixed >> 16) % uint32(len(noise)))
}

func waved(gtx Context, th *theme.Theme, all []letter, front float32, draw painter) {
	for index, one := range all {
		away := front - float32(index) - 0.5
		lift := float32(0)

		if front > 0 {
			lift = float32(math.Exp(-float64(away * away / waveReach)))
		}

		off := op.Offset(image.Pt(one.from, -int(lift*float32(gtx.Dp(waveRise))))).Push(gtx.Ops)
		draw(gtx, one.text, kit.Lerp(th.TextFaint, th.Text, min(max(front-float32(index), 0), 1)))
		off.Pop()
	}
}
