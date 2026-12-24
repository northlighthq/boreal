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

func (r *Row) Update(gtx C) RowEvents {
	var ev RowEvents

	for {
		c, ok := r.clk.Update(gtx)

		if !ok {
			break
		}

		ev.Click = true
		ev.Modifiers = c.Modifiers

		if c.NumClicks >= 2 || time.Since(r.lastClick) < doubleClick {
			ev.DoubleClick = true
			r.lastClick = time.Time{}
			continue
		}

		r.lastClick = time.Now()
	}

	for {
		e, ok := gtx.Event(pointer.Filter{Target: &r.secondary, Kinds: pointer.Press})

		if !ok {
			break
		}

		if pe, ok := e.(pointer.Event); ok && pe.Buttons.Contain(pointer.ButtonSecondary) {
			ev.Context = true
			ev.At = pe.Position.Round()
		}
	}

	if ev.Click || ev.Context {
		gtx.Execute(op.InvalidateCmd{})
	}

	return ev
}

func (r *Row) Hovered() bool {
	return r.clk.Hovered()
}

type RowOpts struct {
	Plain    bool
	Selected bool
	Focused  bool
	Height   unit.Dp
	Indent   unit.Dp
}

func (k *Kit) Row(gtx C, r *Row, o RowOpts, w W) D {
	th := k.Th
	h := o.Height

	if h == 0 {
		h = th.RowHeight
	}

	return r.clk.Layout(gtx, func(gtx C) D {
		height := gtx.Dp(h)
		width := gtx.Constraints.Max.X
		size := image.Pt(width, height)

		hv := k.Hover(gtx, Key(&r.clk, keyHover), r.clk.Hovered())
		sel := k.Animated(gtx, Key(r, keyActive), B2F(o.Selected), Normal)
		selColor := th.Inactive

		if o.Focused {
			selColor = th.Selection
		}

		inner := image.Rect(gtx.Dp(6), 1, width-gtx.Dp(6), height-1)
		radius := gtx.Dp(th.RadiusSmall)

		if bg := Lerp(Fade(th.Hover, hv), selColor, sel); bg.A > 0 && !o.Plain {
			RRect(gtx, inner, radius, bg)
		}

		area := clip.Rect{Max: size}.Push(gtx.Ops)
		event.Op(gtx.Ops, &r.secondary)
		pointer.CursorPointer.Add(gtx.Ops)
		area.Pop()

		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 12 + o.Indent, Right: 12}.Layout(gtx, func(gtx C) D {
			cg := gtx
			cg.Constraints.Min.Y = 0
			rec := op.Record(gtx.Ops)
			d := w(cg)
			call := rec.Stop()
			off := op.Offset(image.Pt(0, (height-d.Size.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			off.Pop()
			return D{Size: image.Pt(d.Size.X, height)}
		})
		return D{Size: size}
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

func (k *Kit) List(gtx C, l *ScrollList, n int, el layout.ListElement) D {
	l.Axis = layout.Vertical

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: l, Kinds: pointer.Enter | pointer.Leave | pointer.Move})

		if !ok {
			break
		}

		if e, ok := ev.(pointer.Event); ok {
			l.inside = e.Kind != pointer.Leave
		}
	}

	if p := l.Position; p.First != l.last.First || p.Offset != l.last.Offset {
		l.last, l.moved = p, gtx.Now
	}

	recent := gtx.Now.Sub(l.moved) < scrollLinger

	if recent {
		gtx.Execute(op.InvalidateCmd{At: l.moved.Add(scrollLinger)})
	}

	a := l.fade.Animate(gtx, B2F(l.inside || recent), Normal)

	if l.Smooth {
		l.glide(gtx)
	}

	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, l)

	st := material.List(k.Mat, &l.List)
	st.Indicator.Color = theme.WithAlpha(k.Th.TextFaint, uint8(0x60*a))
	st.Indicator.HoverColor = theme.WithAlpha(k.Th.TextMuted, uint8(0xa0*a))
	st.Indicator.MinorWidth = 4
	st.Indicator.CornerRadius = 2
	st.Track.MinorPadding = 2
	st.AnchorStrategy = material.Overlay
	dims := st.Layout(gtx, n, el)

	if l.Smooth {
		l.edgeFades(gtx, k.Th.Editor, dims.Size)
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, &l.wheel)
		pass.Pop()
	}

	area.Pop()
	return dims
}

func (l *ScrollList) glide(gtx C) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &l.wheel, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -smoothScrollMax, Max: smoothScrollMax}})

		if !ok {
			break
		}

		if e, isPointer := ev.(pointer.Event); isPointer {
			l.pending += e.Scroll.Y
		}
	}

	atTop := l.Position.First == 0 && l.Position.Offset <= 0

	if (l.pending > 0 && !l.Position.BeforeEnd) || (l.pending < 0 && atTop) {
		l.pending = 0
	}

	if l.pending == 0 {
		return
	}

	step := l.pending * smoothScrollEase

	if step > -1 && step < 1 {
		step = l.pending
	}

	l.Position.Offset += int(step)
	l.pending -= float32(int(step))

	if l.pending > -1 && l.pending < 1 {
		l.pending = 0
	}

	gtx.Execute(op.InvalidateCmd{})
}

func (l *ScrollList) edgeFades(gtx C, base color.NRGBA, size image.Point) {
	height := gtx.Dp(edgeFadeHeight)
	clear := theme.WithAlpha(base, 0)

	if l.Position.First > 0 || l.Position.Offset > 0 {
		top := clip.Rect{Max: image.Pt(size.X, height)}.Push(gtx.Ops)
		paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Color1: base, Stop2: f32.Pt(0, float32(height)), Color2: clear}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		top.Pop()
	}

	if l.Position.BeforeEnd {
		bottom := clip.Rect{Min: image.Pt(0, size.Y-height), Max: size}.Push(gtx.Ops)
		paint.LinearGradientOp{Stop1: f32.Pt(0, float32(size.Y)), Color1: base, Stop2: f32.Pt(0, float32(size.Y-height)), Color2: clear}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		bottom.Pop()
	}
}
