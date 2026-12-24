package effect

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/format"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const (
	Linger = 900 * time.Millisecond

	frame       = 16 * time.Millisecond
	noiseStep   = 70 * time.Millisecond
	scanCycle   = 1200 * time.Millisecond
	checkPop    = 220 * time.Millisecond
	lineFade    = 500 * time.Millisecond
	ringStroke  = unit.Dp(1.75)
	lineHeight  = unit.Dp(2)
	linePad     = unit.Dp(12)
	softEdge    = unit.Dp(14)
	softSteps   = 7
	scanReach   = unit.Dp(18)
	waveRise    = unit.Dp(4)
	waveReach   = 1.1
	cursorWidth = unit.Dp(8)
	columnWidth = unit.Dp(64)
	blockCount  = 8
	blockWidth  = unit.Dp(6)
	blockHeight = unit.Dp(10)
	blockGap    = unit.Dp(2)
	iconSize    = unit.Dp(16)
	noise       = "#%&@$*+=<>/{}[]01xz|!:;"
)

type Style struct {
	ID    string
	Label string
}

var Styles = []Style{
	{config.UploadGlow, "Light up"},
	{config.UploadDecode, "Decode"},
	{config.UploadType, "Typing"},
	{config.UploadWave, "Wave"},
	{config.UploadScan, "Scanner"},
	{config.UploadBlocks, "Blocks"},
	{config.UploadCount, "Counter"},
	{config.UploadRing, "Ring"},
	{config.UploadLine, "Thin line"},
	{config.UploadNone, "None"},
}

var byLetter = map[string]struct{}{config.UploadDecode: {}, config.UploadType: {}, config.UploadWave: {}}

type Row struct {
	Style   string
	Name    string
	Weight  font.Weight
	Size    int64
	Shown   float32
	Waiting bool
	Done    bool
	Since   time.Duration
}

func (row Row) Icon(gtx Context, th *theme.Theme, icon *icons.Icon, tint color.NRGBA) Dimensions {
	if row.Style == config.UploadRing && !row.Done {
		return ring(gtx, th, row.Shown)
	}

	if row.Style == config.UploadRing && row.Since < Linger {
		return check(gtx, th, row.Since)
	}

	return icon.Layout(gtx, iconSize, tint)
}

func (row Row) Label(ui *kit.Kit, gtx Context) Dimensions {
	dims := row.name(ui, gtx)
	dims.Size.X = max(dims.Size.X, gtx.Constraints.Max.X)
	return dims
}

func (row Row) name(ui *kit.Kit, gtx Context) Dimensions {
	th := ui.Th
	name := row.Name

	if ui.Redact != nil {
		name = ui.Redact(name)
	}

	draw := func(gtx Context, value string, tint color.NRGBA) Dimensions {
		gtx.Constraints.Min = image.Point{}
		return ui.Label(gtx, kit.TextStyle{Weight: row.Weight, Color: tint, MaxLines: 1}, value)
	}

	if row.Done {
		return draw(gtx, name, th.Text)
	}

	switch row.Style {
	case config.UploadNone:
		return draw(gtx, name, th.Text)
	case config.UploadRing, config.UploadLine, config.UploadBlocks:
		return draw(gtx, name, th.TextMuted)
	case config.UploadCount:
		return draw(gtx, name, kit.Lerp(th.TextFaint, th.Text, row.Shown))
	}

	rec := op.Record(gtx.Ops)
	dims := draw(gtx, name, th.TextFaint)
	base := rec.Stop()

	if _, ok := byLetter[row.Style]; ok {
		if letters, ok := split(gtx, name, dims.Size.X, draw); ok {
			row.letters(gtx, th, name, letters, dims.Size, draw)
			return dims
		}
	}

	base.Add(gtx.Ops)
	at := int(float32(dims.Size.X) * row.Shown)

	if row.Style == config.UploadScan {
		lit(gtx, dims.Size, at, 0, func(gtx Context) { draw(gtx, name, th.TextMuted) })
		scan(gtx, dims.Size, func(gtx Context) { draw(gtx, name, th.Text) })
		return dims
	}

	lit(gtx, dims.Size, at, gtx.Dp(softEdge), func(gtx Context) { draw(gtx, name, th.Text) })
	return dims
}

func (row Row) Detail(ui *kit.Kit, gtx Context) Dimensions {
	th := ui.Th
	label := fmt.Sprintf("%d%%", int(row.Shown*100))
	tint := th.TextMuted

	if row.Waiting {
		label = "Waiting"
	}

	if row.Style == config.UploadCount && !row.Waiting {
		label, tint = format.Size(int64(float64(row.Size)*float64(row.Shown))), th.Text
	}

	number := func(gtx Context) Dimensions {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(columnWidth), gtx.Dp(columnWidth)
		return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: tint, MaxLines: 1, Align: text.End}, label)
	}

	if row.Style != config.UploadBlocks || row.Waiting {
		return number(gtx)
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions { return blocks(gtx, th, row.Shown) }),
		layout.Rigid(number),
	)
}

func (row Row) Under(gtx Context, th *theme.Theme, size image.Point) {
	if row.Style != config.UploadLine {
		return
	}

	alpha := float32(0.9)

	if row.Done {
		alpha *= max(1-float32(row.Since)/float32(lineFade), 0)
		keepMoving(gtx, row.Since < lineFade)
	}

	pad, height := gtx.Dp(linePad), gtx.Dp(lineHeight)
	width := int(float32(size.X-2*pad) * row.Shown)

	if width > 0 && alpha > 0 {
		kit.RRect(gtx, image.Rect(pad, size.Y-height-1, pad+width, size.Y-1), height/2, kit.Fade(strong(th), alpha))
	}
}

func strong(th *theme.Theme) color.NRGBA {
	if th.Colorful() {
		return th.Accent
	}

	return th.Text
}

func keepMoving(gtx Context, on bool) {
	if on {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(frame)})
	}
}

func window(gtx Context, from, to, height int, alpha float32, draw func(gtx Context)) {
	if to <= from || alpha <= 0 {
		return
	}

	defer clip.Rect(image.Rect(from, 0, to, height)).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, min(alpha, 1)).Pop()
	draw(gtx)
}

func lit(gtx Context, size image.Point, at, soft int, draw func(gtx Context)) {
	if at <= 0 {
		return
	}

	soft = min(soft, at, size.X-at)
	start := at - soft
	window(gtx, 0, start, size.Y, 1, draw)

	for index := range softSteps {
		from, to := start+2*soft*index/softSteps, start+2*soft*(index+1)/softSteps
		window(gtx, from, to, size.Y, 1-(float32(index)+0.5)/softSteps, draw)
	}
}

func scan(gtx Context, size image.Point, draw func(gtx Context)) {
	reach := gtx.Dp(scanReach)
	turn := float32(gtx.Now.UnixNano()%int64(scanCycle)) / float32(scanCycle)
	middle := int(float32(size.X+2*reach)*turn) - reach

	for index := range 2 * softSteps {
		from := middle - reach + reach*index/softSteps
		to := middle - reach + reach*(index+1)/softSteps
		away := math.Abs(float64(index)+0.5-softSteps) / softSteps
		window(gtx, max(from, 0), min(to, size.X), size.Y, float32(1-away), draw)
	}

	keepMoving(gtx, true)
}

func blocks(gtx Context, th *theme.Theme, shown float32) Dimensions {
	width, height, gap := gtx.Dp(blockWidth), gtx.Dp(blockHeight), gtx.Dp(blockGap)

	for index := range blockCount {
		x := index * (width + gap)
		on := min(max(shown*blockCount-float32(index), 0), 1)
		kit.Rect(gtx, image.Rect(x, 0, x+width, height), kit.Fade(th.Text, 0.03))
		kit.Rect(gtx, image.Rect(x, 0, x+int(float32(width)*on), height), strong(th))
	}

	return Dimensions{Size: image.Pt(blockCount*(width+gap), height)}
}

func ring(gtx Context, th *theme.Theme, shown float32) Dimensions {
	side := gtx.Dp(iconSize)
	stroke := float32(gtx.Dp(ringStroke))
	inset := int(math.Ceil(float64(stroke)/2)) + 1
	track := clip.Ellipse{Min: image.Pt(inset, inset), Max: image.Pt(side-inset, side-inset)}
	paint.FillShape(gtx.Ops, th.FieldLine, clip.Stroke{Path: track.Path(gtx.Ops), Width: stroke}.Op())

	if shown > 0 {
		center := f32.Pt(float32(side)/2, float32(side)/2)
		var arc clip.Path
		arc.Begin(gtx.Ops)
		arc.MoveTo(f32.Pt(center.X, float32(inset)))
		arc.ArcTo(center, center, shown*2*math.Pi)
		paint.FillShape(gtx.Ops, strong(th), clip.Stroke{Path: arc.End(), Width: stroke}.Op())
	}

	return Dimensions{Size: image.Pt(side, side)}
}

func check(gtx Context, th *theme.Theme, since time.Duration) Dimensions {
	at := kit.EaseOut(min(float32(since)/float32(checkPop), 1))
	center := f32.Pt(float32(gtx.Dp(iconSize))/2, float32(gtx.Dp(iconSize))/2)
	scale := 0.6 + 0.4*at
	defer op.Affine(f32.Affine2D{}.Scale(center, f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
	keepMoving(gtx, true)
	return icons.Check.Layout(gtx, iconSize, kit.Fade(th.Success, at))
}
