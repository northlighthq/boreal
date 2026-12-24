package kit

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/northlighthq/windgate/internal/common/theme"
)

const doubleClick = 400 * time.Millisecond

type Row struct {
	clk       widget.Clickable
	lastClick time.Time
	secondary bool
}

type RowEvents struct {
	Click       bool
	DoubleClick bool
	Context     bool
	At          image.Point
	Modifiers   key.Modifiers
}

func (row *Row) Update(gtx Context) RowEvents {
	var ev RowEvents

	for {
		click, ok := row.clk.Update(gtx)

		if !ok {
			break
		}

		ev.Click = true
		ev.Modifiers = click.Modifiers

		if click.NumClicks >= 2 || time.Since(row.lastClick) < doubleClick {
			ev.DoubleClick = true
			row.lastClick = time.Time{}
			continue
		}

		row.lastClick = time.Now()
	}

	for {
		received, ok := gtx.Event(pointer.Filter{Target: &row.secondary, Kinds: pointer.Press})

		if !ok {
			break
		}

		if pe, ok := received.(pointer.Event); ok && pe.Buttons.Contain(pointer.ButtonSecondary) {
			ev.Context = true
			ev.At = pe.Position.Round()
		}
	}

	if ev.Click || ev.Context {
		gtx.Execute(op.InvalidateCmd{})
	}

	return ev
}

func (row *Row) Hovered() bool {
	return row.clk.Hovered()
}

type RowOpts struct {
	Plain    bool
	Selected bool
	Focused  bool
	Height   unit.Dp
	Indent   unit.Dp
}

func (ui *Kit) Row(gtx Context, row *Row, rowOpts RowOpts, content Widget) Dimensions {
	th := ui.Th
	tall := rowOpts.Height

	if tall == 0 {
		tall = th.RowHeight
	}

	return row.clk.Layout(gtx, func(gtx Context) Dimensions {
		height := gtx.Dp(tall)
		width := gtx.Constraints.Max.X
		size := image.Pt(width, height)

		hv := ui.Hover(gtx, Key(&row.clk, keyHover), row.clk.Hovered())
		sel := ui.Animated(gtx, Key(row, keyActive), B2F(rowOpts.Selected), Normal)
		selColor := th.Inactive

		if rowOpts.Focused {
			selColor = th.Selection
		}

		inner := image.Rect(gtx.Dp(6), 1, width-gtx.Dp(6), height-1)
		radius := gtx.Dp(th.RadiusSmall)

		if bg := Lerp(Fade(th.Hover, hv), selColor, sel); bg.A > 0 && !rowOpts.Plain {
			RRect(gtx, inner, radius, bg)
		}

		area := clip.Rect{Max: size}.Push(gtx.Ops)
		event.Op(gtx.Ops, &row.secondary)
		pointer.CursorPointer.Add(gtx.Ops)
		area.Pop()

		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 12 + rowOpts.Indent, Right: 12}.Layout(gtx, func(gtx Context) Dimensions {
			cg := gtx
			cg.Constraints.Min.Y = 0
			rec := op.Record(gtx.Ops)
			dims := content(cg)
			call := rec.Stop()
			off := op.Offset(image.Pt(0, (height-dims.Size.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			off.Pop()
			return Dimensions{Size: image.Pt(dims.Size.X, height)}
		})
		return Dimensions{Size: size}
	})
}

type ScrollList struct {
	widget.List
	Smooth  bool
	last    layout.Position
	moved   time.Time
	inside  bool
	fade    Anim
	pending float32
	wheel   bool
}

const (
	scrollLinger     = 900 * time.Millisecond
	smoothScrollEase = 0.28
	smoothScrollMax  = 1 << 14
	edgeFadeHeight   = unit.Dp(20)
)

func (ui *Kit) List(gtx Context, list *ScrollList, count int, el layout.ListElement) Dimensions {
	list.Axis = layout.Vertical

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: list, Kinds: pointer.Enter | pointer.Leave | pointer.Move})

		if !ok {
			break
		}

		if pointerEvent, ok := ev.(pointer.Event); ok {
			list.inside = pointerEvent.Kind != pointer.Leave
		}
	}

	if position := list.Position; position.First != list.last.First || position.Offset != list.last.Offset {
		list.last, list.moved = position, gtx.Now
	}

	recent := gtx.Now.Sub(list.moved) < scrollLinger

	if recent {
		gtx.Execute(op.InvalidateCmd{At: list.moved.Add(scrollLinger)})
	}

	alpha := list.fade.Animate(gtx, B2F(list.inside || recent), Normal)

	if list.Smooth {
		list.glide(gtx)
	}

	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, list)

	st := material.List(ui.Mat, &list.List)
	st.Indicator.Color = theme.WithAlpha(ui.Th.TextFaint, uint8(0x60*alpha))
	st.Indicator.HoverColor = theme.WithAlpha(ui.Th.TextMuted, uint8(0xa0*alpha))
	st.Indicator.MinorWidth = 4
	st.Indicator.CornerRadius = 2
	st.Track.MinorPadding = 2
	st.AnchorStrategy = material.Overlay
	dims := st.Layout(gtx, count, el)

	if list.Smooth {
		list.edgeFades(gtx, ui.Th.Editor, dims.Size)
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, &list.wheel)
		pass.Pop()
	}

	area.Pop()
	return dims
}

func (list *ScrollList) glide(gtx Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &list.wheel, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -smoothScrollMax, Max: smoothScrollMax}})

		if !ok {
			break
		}

		if pointerEvent, isPointer := ev.(pointer.Event); isPointer {
			list.pending += pointerEvent.Scroll.Y
		}
	}

	atTop := list.Position.First == 0 && list.Position.Offset <= 0

	if (list.pending > 0 && !list.Position.BeforeEnd) || (list.pending < 0 && atTop) {
		list.pending = 0
	}

	if list.pending == 0 {
		return
	}

	step := list.pending * smoothScrollEase

	if step > -1 && step < 1 {
		step = list.pending
	}

	list.Position.Offset += int(step)
	list.pending -= float32(int(step))

	if list.pending > -1 && list.pending < 1 {
		list.pending = 0
	}

	gtx.Execute(op.InvalidateCmd{})
}

func (list *ScrollList) edgeFades(gtx Context, base color.NRGBA, size image.Point) {
	height := gtx.Dp(edgeFadeHeight)
	clear := theme.WithAlpha(base, 0)

	if list.Position.First > 0 || list.Position.Offset > 0 {
		top := clip.Rect{Max: image.Pt(size.X, height)}.Push(gtx.Ops)
		paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Color1: base, Stop2: f32.Pt(0, float32(height)), Color2: clear}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		top.Pop()
	}

	if list.Position.BeforeEnd {
		bottom := clip.Rect{Min: image.Pt(0, size.Y-height), Max: size}.Push(gtx.Ops)
		paint.LinearGradientOp{Stop1: f32.Pt(0, float32(size.Y)), Color1: base, Stop2: f32.Pt(0, float32(size.Y-height)), Color2: clear}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		bottom.Pop()
	}
}
