package kit

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/northlighthq/windgate/internal/common/fonts"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/common/shape"
	"github.com/northlighthq/windgate/internal/common/theme"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
	Widget     = layout.Widget
)

const (
	minIconLuma = 0.45
	maxIconLuma = 0.7
)

type Kit struct {
	Th     *theme.Theme
	Shaper *text.Shaper
	Mat    *material.Theme
	Exit   float32

	anims  map[animKey]*Anim
	pruned time.Time

	pointer f32.Point
	window  image.Point
	tip     tooltipState

	narrow  bool
	presses int
	active  time.Time

	Redact func(string) string
}

func New(th *theme.Theme, shaper *text.Shaper) *Kit {
	ui := &Kit{Shaper: shaper}
	ui.SetTheme(th)
	return ui
}

func (ui *Kit) SetTheme(th *theme.Theme) {
	ui.Th = th

	base := material.NewTheme()
	base.Shaper = ui.Shaper
	base.Face = ui.typeface()
	base.TextSize = th.TextSize
	base.Palette = material.Palette{Fg: th.Text, Bg: th.Panel, ContrastBg: th.Accent, ContrastFg: th.OnAccent}
	ui.Mat = base
}

func (ui *Kit) Font(weight font.Weight) font.Font {
	return font.Font{Typeface: ui.typeface(), Weight: weight}
}

func (ui *Kit) typeface() font.Typeface {
	if ui.Th == nil || ui.Th.Typeface == "" {
		return fonts.UI
	}

	return ui.Th.Typeface
}

type TextStyle struct {
	Size     unit.Sp
	Color    color.NRGBA
	Weight   font.Weight
	MaxLines int
	Align    text.Alignment
	Mono     bool
	Face     font.Typeface
}

func (ui *Kit) Label(gtx Context, st TextStyle, value string) Dimensions {
	if ui.Redact != nil {
		value = ui.Redact(value)
	}

	if st.Size == 0 {
		st.Size = ui.Th.TextSize
	}

	if st.Color == (color.NRGBA{}) {
		st.Color = ui.Th.Text
	}

	if st.MaxLines == 0 {
		st.MaxLines = 1
	}

	face := ui.Font(st.Weight)

	switch {
	case st.Face != "":
		face = font.Font{Typeface: st.Face, Weight: st.Weight}
	case st.Mono:
		face = font.Font{Typeface: fonts.Mono, Weight: st.Weight}
	}

	minX := gtx.Constraints.Min.X
	gtx.Constraints.Min.Y = 0

	if st.Align == text.Start {
		gtx.Constraints.Min.X = 0
	}

	mat := op.Record(gtx.Ops)
	paint.ColorOp{Color: st.Color}.Add(gtx.Ops)
	call := mat.Stop()

	dims := widget.Label{MaxLines: st.MaxLines, Alignment: st.Align}.Layout(gtx, ui.Shaper, face, st.Size, value, call)
	dims.Size.X = max(dims.Size.X, minX)
	return dims
}

func (ui *Kit) Text(gtx Context, value string) Dimensions {
	return ui.Label(gtx, TextStyle{}, value)
}

func (ui *Kit) Muted(gtx Context, value string) Dimensions {
	return ui.Label(gtx, TextStyle{Color: ui.Th.TextMuted}, value)
}

func (ui *Kit) Small(gtx Context, value string) Dimensions {
	return ui.Label(gtx, TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextMuted}, value)
}

func (ui *Kit) Strong(gtx Context, value string) Dimensions {
	return ui.Label(gtx, TextStyle{Weight: font.Medium}, value)
}

func (ui *Kit) Title(gtx Context, value string) Dimensions {
	return ui.Label(gtx, TextStyle{Size: ui.Th.TextSizeTitle, Weight: font.Medium}, value)
}

func Fill(gtx Context, tint color.NRGBA) Dimensions {
	paint.FillShape(gtx.Ops, tint, clip.Rect{Max: gtx.Constraints.Min}.Op())
	return Dimensions{Size: gtx.Constraints.Min}
}

func Rect(gtx Context, area image.Rectangle, tint color.NRGBA) {
	paint.FillShape(gtx.Ops, tint, clip.Rect(area).Op())
}

func RRect(gtx Context, area image.Rectangle, radius int, tint color.NRGBA) {
	paint.FillShape(gtx.Ops, tint, clip.UniformRRect(area, radius).Op(gtx.Ops))
}

func Border(gtx Context, area image.Rectangle, radius int, width float32, tint color.NRGBA) {
	paint.FillShape(gtx.Ops, tint, clip.Outline{Path: shape.Ring(gtx.Ops, area, float32(radius), width)}.Op())
}

func Background(gtx Context, bg color.NRGBA, radius unit.Dp, content Widget) Dimensions {
	macro := op.Record(gtx.Ops)
	dims := content(gtx)
	call := macro.Stop()

	if bg.A > 0 {
		RRect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(radius), bg)
	}

	call.Add(gtx.Ops)
	return dims
}

func (ui *Kit) Divider(gtx Context, vertical bool) Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, 1)

	if vertical {
		size = image.Pt(1, gtx.Constraints.Max.Y)
	}

	Rect(gtx, image.Rectangle{Max: size}, ui.Th.Divider)
	return Dimensions{Size: size}
}

func (ui *Kit) Separator(gtx Context, vertical bool) Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, 1)

	if vertical {
		size = image.Pt(1, gtx.Constraints.Max.Y)
	}

	Rect(gtx, image.Rectangle{Max: size}, ui.Th.Border)
	return Dimensions{Size: size}
}

func Cursor(gtx Context, size image.Point, cursor pointer.Cursor) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	cursor.Add(gtx.Ops)
}

func Gap(dp unit.Dp) Widget {
	return func(gtx Context) Dimensions {
		px := gtx.Dp(dp)
		return Dimensions{Size: image.Pt(px, px)}
	}
}

func PadXY(x, y unit.Dp, content Widget) Widget {
	return func(gtx Context) Dimensions {
		return layout.Inset{Left: x, Right: x, Top: y, Bottom: y}.Layout(gtx, content)
	}
}

func (ui *Kit) IconTint(tint, fallback color.NRGBA) color.NRGBA {
	if tint.A == 0 {
		return fallback
	}

	return LegibleTint(tint, ui.Th.Text, ui.Th.Dark)
}

func LegibleTint(tint, text color.NRGBA, dark bool) color.NRGBA {
	length := luma(tint)

	if dark && length < minIconLuma {
		return Lerp(tint, text, (minIconLuma-length)/(1-length))
	}

	if !dark && length > maxIconLuma {
		return Lerp(tint, text, (length-maxIconLuma)/length)
	}

	return tint
}

func luma(tint color.NRGBA) float32 {
	return (0.299*float32(tint.R) + 0.587*float32(tint.G) + 0.114*float32(tint.B)) / 255
}

func (ui *Kit) Avatar(gtx Context, initials string, bg color.NRGBA, size unit.Dp) Dimensions {
	px := gtx.Dp(size)
	area := image.Rect(0, 0, px, px)
	RRect(gtx, area, px/4, ui.Th.Selection)
	Border(gtx, area, px/4, 1, ui.Th.FieldLine)

	gtx.Constraints = layout.Exact(image.Pt(px, px))
	return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min = image.Point{}
		return ui.Label(gtx, TextStyle{
			Size:   unit.Sp(float32(size) * 0.42),
			Color:  ui.Th.TextMuted,
			Weight: font.Medium,
		}, initials)
	})
}

func Dot(gtx Context, tint color.NRGBA, size unit.Dp) Dimensions {
	px := gtx.Dp(size)
	paint.FillShape(gtx.Ops, tint, clip.Ellipse{Max: image.Pt(px, px)}.Op(gtx.Ops))
	return Dimensions{Size: image.Pt(px, px)}
}

func (ui *Kit) Badge(gtx Context, value string, tint color.NRGBA) Dimensions {
	macro := op.Record(gtx.Ops)
	dims := PadXY(6, 1, func(gtx Context) Dimensions {
		return ui.Label(gtx, TextStyle{Size: ui.Th.TextSizeSmall - 1, Color: tint, Weight: font.Medium}, value)
	})(gtx)
	call := macro.Stop()
	box := image.Rectangle{Max: dims.Size}
	radius := gtx.Dp(ui.Th.RadiusSmall)
	RRect(gtx, box, radius, Fade(tint, badgeFill))
	Border(gtx, box, radius, 1, Fade(tint, badgeLine))
	call.Add(gtx.Ops)
	return dims
}

const (
	badgeFill = 0.06
	badgeLine = 0.35
)

func (ui *Kit) Kbd(gtx Context, value string) Dimensions {
	return ui.Label(gtx, TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextFaint}, keys.Label(value))
}

func (ui *Kit) PanelTitle(gtx Context, title string) Dimensions {
	if ui.Th.StrongTitles {
		return ui.Label(gtx, TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextMuted, Weight: font.SemiBold}, title)
	}

	return ui.Label(gtx, TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextFaint}, title)
}

func (ui *Kit) SectionTitle(gtx Context, value string) Dimensions {
	if value != "" {
		value = strings.ToUpper(value[:1]) + strings.ToLower(value[1:])
	}

	return ui.Label(gtx, TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextMuted, Weight: font.SemiBold}, value)
}

func (ui *Kit) ReadPointer(gtx Context) {
	ui.window = gtx.Constraints.Max

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &ui.pointer, Kinds: pointer.Move | pointer.Press | pointer.Drag | pointer.Enter})

		if !ok {
			break
		}

		if pointerEvent, ok := ev.(pointer.Event); ok {
			ui.pointer = pointerEvent.Position
			ui.active = time.Now()

			if pointerEvent.Kind == pointer.Press {
				ui.presses++
			}
		}
	}
}

func (ui *Kit) TrackPointer(gtx Context) {
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: ui.window}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &ui.pointer)
}

func (ui *Kit) Pointer() f32.Point { return ui.pointer }

func (ui *Kit) Presses() int { return ui.presses }

func (ui *Kit) CodeBox(gtx Context, text string, tint color.NRGBA) Dimensions {
	th := ui.Th
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	rec := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 10, Right: 10, Top: 8, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return ui.Label(gtx, TextStyle{Mono: true, Size: th.TextSizeSmall, Color: tint, MaxLines: 8}, text)
	})
	call := rec.Stop()
	area := image.Rectangle{Max: dims.Size}
	RRect(gtx, area, gtx.Dp(th.RadiusSmall), Lerp(th.Field, th.Window, 0.5))
	Border(gtx, area, gtx.Dp(th.RadiusSmall), 1, th.Border)
	call.Add(gtx.Ops)
	return dims
}

func (ui *Kit) LastActive() time.Time { return ui.active }
