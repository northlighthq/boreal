package desktop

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
	"gioui.org/widget"
	"github.com/northlighthq/windgate/internal/common/kit"
)

func (c *chrome) tooltip(a *App, gtx C, anchor image.Point, label, shortcut string) {
	c.placeTooltip(a, gtx, anchor, label, shortcut, tipRight)
}

func (c *chrome) placeTooltip(a *App, gtx C, anchor image.Point, label, shortcut string, place tipPlacement) {
	if c.tip.label != label || gtx.Now.Sub(c.tip.seen) > tooltipGap {
		c.tip.label, c.tip.since = label, gtx.Now
		c.tip.show.Set(0)
	}

	c.tip.seen = gtx.Now

	if wait := c.tip.since.Add(tooltipDelay); gtx.Now.Before(wait) {
		gtx.Execute(op.InvalidateCmd{At: wait})
		return
	}

	k := a.kit
	th := a.th()
	shown := c.tip.show.Animate(gtx, 1, kit.Fast)
	fill := th.Popup

	if th.Chrome.Glass {
		fill = th.GlassRaised
	}

	rec := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(tooltipMaxWidth), gtx.Dp(tooltipMaxHeight))}
	macro := op.Record(g.Ops)
	text := layout.Inset{Left: 10, Right: 8, Top: 6, Bottom: 6}.Layout(g, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Text, Weight: font.Medium}, label)
			}),
			layout.Rigid(func(gtx C) D {
				if shortcut == "" {
					return D{}
				}

				return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D { return k.Shortcut(gtx, shortcut) })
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
	case tipBelowStart, tipBelowEnd:
		origin = image.Pt(0, anchor.Y+arrow+gtx.Dp(4)-slide)
		tipX := float32(anchor.X) / 2

		if place == tipBelowEnd {
			origin.X = anchor.X - text.Size.X
			tipX = size.X - float32(anchor.X)/2
		}

		tip, sideA, sideB = f32.Pt(tipX, -float32(arrow)), f32.Pt(tipX-float32(arrow), 0), f32.Pt(tipX+float32(arrow), 0)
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
	kit.RRect(gtx, box, gtx.Dp(th.RadiusSmall), fill)
	kit.Border(gtx, box, gtx.Dp(th.RadiusSmall), 1, th.Border)
	body.Add(gtx.Ops)
	off.Pop()
	fade.Pop()
	op.Defer(gtx.Ops, rec.Stop())
}

type tipPlacement int

const (
	tipRight tipPlacement = iota
	tipBelowStart
	tipBelowEnd
)

type tooltipState struct {
	label string
	since time.Time
	seen  time.Time
	show  kit.Anim
}

const (
	tooltipDelay      = 350 * time.Millisecond
	tooltipGap        = 120 * time.Millisecond
	tooltipMaxWidth   = unit.Dp(280)
	tooltipMaxHeight  = unit.Dp(40)
	tooltipArrow      = unit.Dp(5)
	tooltipSlide      = unit.Dp(6)
	toolShortcutCount = 6
	settingsShortcut  = "Ctrl+Alt+S"
)

func (c *chrome) buttonTip(a *App, gtx C, clk *widget.Clickable, size image.Point, label, shortcut string, place tipPlacement) {
	if clk.Hovered() {
		c.placeTooltip(a, gtx, size, label, shortcut, place)
	}
}
