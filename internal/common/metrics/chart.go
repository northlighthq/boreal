package metrics

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/sshx"
)

const historyLen = 60

type History struct {
	CPU, Mem, Disk []float64
	Rx, Tx         []float64
}

func (history *History) Push(stats sshx.Stats) {
	push := func(xs []float64, value float64) []float64 {
		xs = append(xs, value)

		if len(xs) > historyLen {
			xs = xs[len(xs)-historyLen:]
		}

		return xs
	}

	if stats.CPU >= 0 {
		history.CPU = push(history.CPU, stats.CPU)
	}

	history.Mem = push(history.Mem, ratio(stats.MemUsed, stats.MemTotal))
	history.Disk = push(history.Disk, ratio(stats.DiskUsed, stats.DiskTotal))

	if stats.RxRate >= 0 {
		history.Rx = push(history.Rx, stats.RxRate)
		history.Tx = push(history.Tx, stats.TxRate)
	}
}

func (history History) Clone() History {
	cp := func(xs []float64) []float64 { return append([]float64(nil), xs...) }
	return History{CPU: cp(history.CPU), Mem: cp(history.Mem), Disk: cp(history.Disk), Rx: cp(history.Rx), Tx: cp(history.Tx)}
}

func level(th *theme.Theme, frac float64) color.NRGBA {
	switch {
	case frac > 0.85:
		return th.Danger
	case !th.Colorful():
		return th.TextMuted
	case frac > 0.6:
		return th.Warning
	}

	return th.Success
}

func peak(series ...[]float64) float64 {
	middle := 0.0

	for _, xs := range series {
		for _, value := range xs {
			middle = max(middle, value)
		}
	}

	return middle
}

func points(series []float64, top float64, size image.Point) []f32.Point {
	count := historyLen

	if len(series) < 2 || top <= 0 {
		return nil
	}

	step := float32(size.X) / float32(count-1)
	off := float32(count-len(series)) * step
	out := make([]f32.Point, len(series))

	for index, sample := range series {
		fraction := float32(min(max(sample/top, 0), 1))
		out[index] = f32.Pt(off+float32(index)*step, float32(size.Y)*(1-fraction))
	}

	return out
}

func area(gtx Context, pts []f32.Point, height int, fill color.NRGBA) {
	if len(pts) < 2 {
		return
	}

	var outline clip.Path
	outline.Begin(gtx.Ops)
	outline.MoveTo(f32.Pt(pts[0].X, float32(height)))

	for _, pt := range pts {
		outline.LineTo(pt)
	}

	outline.LineTo(f32.Pt(pts[len(pts)-1].X, float32(height)))
	outline.Close()
	paint.FillShape(gtx.Ops, fill, clip.Outline{Path: outline.End()}.Op())
}

func line(gtx Context, pts []f32.Point, width float32, col color.NRGBA) {
	if len(pts) < 2 {
		return
	}

	var outline clip.Path
	outline.Begin(gtx.Ops)
	outline.MoveTo(f32.Pt(pts[0].X, pts[0].Y-width/2))

	for _, pt := range pts[1:] {
		outline.LineTo(f32.Pt(pt.X, pt.Y-width/2))
	}

	for index := len(pts) - 1; index >= 0; index-- {
		outline.LineTo(f32.Pt(pts[index].X, pts[index].Y+width/2))
	}

	outline.Close()
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: outline.End()}.Op())
}

type series struct {
	values []float64
	color  color.NRGBA
	fill   bool
}

func chart(gtx Context, size image.Point, top float64, ss ...series) Dimensions {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	pad := gtx.Dp(1)
	inner := image.Pt(size.X, size.Y-2*pad)
	defer op.Offset(image.Pt(0, pad)).Push(gtx.Ops).Pop()

	for _, series := range ss {
		pts := points(series.values, top, inner)

		if series.fill {
			area(gtx, pts, inner.Y, kit.Fade(series.color, 0.22))
		}

		line(gtx, pts, float32(gtx.Dp(1))*1.5, series.color)
	}

	return Dimensions{Size: size}
}

func netColor(th *theme.Theme) color.NRGBA {
	if th.Colorful() {
		return th.Accent
	}

	return th.Text
}

func iconColor(th *theme.Theme, metric metric) color.NRGBA {
	if !th.Colorful() || len(metric.chart) == 0 {
		return th.TextMuted
	}

	return metric.chart[0].color
}
