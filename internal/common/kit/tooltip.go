package kit

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

type TipPlacement int

const (
	TipRight TipPlacement = iota
	TipBelowStart
	TipBelowEnd
	TipAbove
)

const (
	tooltipDelay     = 350 * time.Millisecond
	tooltipGap       = 120 * time.Millisecond
	tooltipMaxWidth  = unit.Dp(280)
	tooltipMaxHeight = unit.Dp(40)
	tooltipArrow     = unit.Dp(5)
	tooltipSlide     = unit.Dp(6)
)

type tooltipState struct {
	label string
	since time.Time
	seen  time.Time
	show  Anim
}

func (ui *Kit) Tooltip(gtx Context, anchor image.Point, label, shortcut string, place TipPlacement) {
	if ui.tip.label != label || gtx.Now.Sub(ui.tip.seen) > tooltipGap {
		ui.tip.label, ui.tip.since = label, gtx.Now
		ui.tip.show.Set(0)
	}

	ui.tip.seen = gtx.Now

	if wait := ui.tip.since.Add(tooltipDelay); gtx.Now.Before(wait) {
		gtx.Execute(op.InvalidateCmd{At: wait})
		return
	}

	th := ui.Th
	shown := ui.tip.show.Animate(gtx, 1, Fast)
	fill := th.Popup

	if th.Chrome.Glass {
		fill = th.GlassRaised
	}

	rec := op.Record(gtx.Ops)
	nested := gtx
	nested.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(tooltipMaxWidth), gtx.Dp(tooltipMaxHeight))}
	macro := op.Record(nested.Ops)
	text := layout.Inset{Left: 10, Right: 8, Top: 6, Bottom: 6}.Layout(nested, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, TextStyle{Size: th.TextSizeSmall, Color: th.Text, Weight: font.Medium}, label)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if shortcut == "" {
					return Dimensions{}
				}

				return layout.Inset{Left: 10}.Layout(gtx, func(gtx Context) Dimensions { return ui.Shortcut(gtx, shortcut) })
			}),
		)
	})
	body := macro.Stop()

	arrow := gtx.Dp(tooltipArrow)
	slide := int(float32(gtx.Dp(tooltipSlide)) * (1 - shown))
	box := image.Rectangle{Max: text.Size}
	size := f32.Pt(float32(text.Size.X), float32(text.Size.Y))
	var origin image.Point
	var tip, sideA, sideB f32.Point

	switch place {
	case TipBelowStart, TipBelowEnd:
		origin = image.Pt(0, anchor.Y+arrow+gtx.Dp(4)-slide)
		tipX := float32(anchor.X) / 2

		if place == TipBelowEnd {
			origin.X = anchor.X - text.Size.X
			tipX = size.X - float32(anchor.X)/2
		}

		tip, sideA, sideB = f32.Pt(tipX, -float32(arrow)), f32.Pt(tipX-float32(arrow), 0), f32.Pt(tipX+float32(arrow), 0)
	case TipAbove:
		origin = image.Pt(anchor.X-text.Size.X, -text.Size.Y-arrow-gtx.Dp(4)+slide)
		tipX := size.X - float32(anchor.X)/2
		tip, sideA, sideB = f32.Pt(tipX, size.Y+float32(arrow)), f32.Pt(tipX-float32(arrow), size.Y), f32.Pt(tipX+float32(arrow), size.Y)
	default:
		origin = image.Pt(anchor.X+arrow+gtx.Dp(2)-slide, (anchor.Y-text.Size.Y)/2)
		tip, sideA, sideB = f32.Pt(-float32(arrow), size.Y/2), f32.Pt(0, size.Y/2-float32(arrow)), f32.Pt(0, size.Y/2+float32(arrow))
	}

	fade := paint.PushOpacity(gtx.Ops, shown)
	off := op.Offset(origin).Push(gtx.Ops)
	var tail clip.Path
	tail.Begin(gtx.Ops)
	tail.MoveTo(sideA)
	tail.LineTo(tip)
	tail.LineTo(sideB)
	tail.Close()
	paint.FillShape(gtx.Ops, fill, clip.Outline{Path: tail.End()}.Op())
	RRect(gtx, box, gtx.Dp(th.RadiusSmall), fill)
	Border(gtx, box, gtx.Dp(th.RadiusSmall), 1, th.Border)
	body.Add(gtx.Ops)
	off.Pop()
	fade.Pop()
	op.Defer(gtx.Ops, rec.Stop())
}
