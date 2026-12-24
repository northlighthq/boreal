package kit

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
)

type ButtonKind uint8

const (
	Primary ButtonKind = iota
	Secondary
	Ghost
	Danger
)

const (
	buttonHeight     = unit.Dp(36)
	buttonPadX       = unit.Dp(16)
	flatButtonHeight = unit.Dp(32)
	flatButtonPadX   = unit.Dp(14)
	iconButton       = unit.Dp(30)
	iconSize         = unit.Dp(18)
)

func (ui *Kit) Button(gtx Context, clk *widget.Clickable, kind ButtonKind, ic *icons.Icon, label string) Dimensions {
	th := ui.Th
	hover := ui.Hover(gtx, Key(clk, keyHover), clk.Hovered())
	progress := ui.Animated(gtx, Key(clk, keyPress), B2F(clk.Pressed()), Fast)

	var bg, fg, line color.NRGBA

	switch kind {
	case Primary:
		bg, fg = Lerp(th.Accent, th.AccentHover, hover), th.OnAccent
	case Danger:
		bg, fg, line = Fade(th.Danger, 0.12+0.1*hover), th.Danger, Fade(th.Danger, 0.5)
	case Secondary:
		bg, fg, line = Fade(th.Hover, hover), th.Text, th.FieldLine

		if th.Chrome.Glass {
			bg, line = Lerp(th.GlassRaised, th.GlassRaisedHover, hover), color.NRGBA{}
		}
	case Ghost:
		bg, fg = Fade(th.Hover, hover), Lerp(th.TextMuted, th.Text, hover)
	}

	bg = Lerp(bg, th.Pressed, progress*0.35)

	weight := font.Medium

	if kind == Primary {
		weight = font.Bold
	}

	boxHeight, padX, radius := buttonHeight, buttonPadX, buttonHeight/2

	if th.Chrome.FlatButtons {
		boxHeight, padX, radius = flatButtonHeight, flatButtonPadX, th.Radius
		weight = font.Medium
	}

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		height := gtx.Dp(boxHeight)
		gtx.Constraints.Min.Y = height

		rec := op.Record(gtx.Ops)
		dims := Background(gtx, bg, radius, func(gtx Context) Dimensions {
			gtx.Constraints.Min.Y = height
			return layout.Inset{Left: padX, Right: padX}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceSides}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions {
						if ic == nil {
							return Dimensions{}
						}

						return layout.Inset{Right: 7}.Layout(gtx, func(gtx Context) Dimensions {
							return ic.Layout(gtx, 16, fg)
						})
					}),
					layout.Rigid(func(gtx Context) Dimensions {
						gtx.Constraints.Min.Y = height
						return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
							return ui.Label(gtx, TextStyle{Color: fg, Weight: weight}, label)
						})
					}),
				)
			})
		})

		if line.A > 0 {
			Border(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(radius), 1, line)
		}

		call := rec.Stop()
		call.Add(gtx.Ops)
		Cursor(gtx, dims.Size, pointer.CursorPointer)
		return dims
	})
}

func (ui *Kit) IconButton(gtx Context, clk *widget.Clickable, ic *icons.Icon, active bool) Dimensions {
	return ui.IconButtonSized(gtx, clk, ic, active, iconButton, iconSize, ui.Th.TextMuted)
}

func (ui *Kit) IconButtonSized(gtx Context, clk *widget.Clickable, ic *icons.Icon, active bool, box, size unit.Dp, fg color.NRGBA) Dimensions {
	th := ui.Th
	hover := ui.Hover(gtx, Key(clk, keyHover), clk.Hovered())
	alpha := ui.Animated(gtx, Key(clk, keyActive), B2F(active), Normal)

	bg := Lerp(Fade(th.Hover, hover), th.Selection, alpha)
	fg = Lerp(Lerp(fg, th.Text, hover), th.Text, alpha)

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		px := gtx.Dp(box)
		sz := image.Pt(px, px)

		if bg.A > 0 {
			RRect(gtx, image.Rectangle{Max: sz}, gtx.Dp(th.Radius), bg)
		}

		gtx.Constraints = layout.Exact(sz)
		layout.Center.Layout(gtx, func(gtx Context) Dimensions {
			return ic.Layout(gtx, size, fg)
		})
		Cursor(gtx, sz, pointer.CursorPointer)
		return Dimensions{Size: sz}
	})
}

func (ui *Kit) Link(gtx Context, clk *widget.Clickable, label string) Dimensions {
	hover := ui.Hover(gtx, Key(clk, keyHover), clk.Hovered())
	return clk.Layout(gtx, func(gtx Context) Dimensions {
		tint := Lerp(ui.Th.TextMuted, ui.Th.Text, hover)
		dims := ui.Label(gtx, TextStyle{Color: tint, Weight: font.Medium}, label)
		Rect(gtx, image.Rect(0, dims.Size.Y-1, dims.Size.X, dims.Size.Y), Lerp(ui.Th.FieldLine, ui.Th.Text, hover))
		Cursor(gtx, dims.Size, pointer.CursorPointer)
		return dims
	})
}
