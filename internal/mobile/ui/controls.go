package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
)

type Kind uint8

const (
	Primary Kind = iota
	Secondary
	Destructive
	Quiet
)

type FieldOpts struct {
	Label    string
	Hint     string
	Help     string
	Mono     bool
	Invalid  bool
	Trailing Widget
}

func SetupField(ed *widget.Editor, hint key.InputHint, secret bool) {
	ed.SingleLine = true
	ed.Submit = true
	ed.InputHint = hint

	if secret {
		ed.Mask = '•'
	}
}

func Field(gtx Context, ui *kit.Kit, ed *widget.Editor, options FieldOpts) Dimensions {
	th := ui.Th
	children := []layout.FlexChild{}

	if options.Label != "" {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: TextSub, Color: th.TextMuted, MaxLines: 1}, options.Label)
			})
		}))
	}

	children = append(children, layout.Rigid(func(gtx Context) Dimensions { return fieldBox(gtx, ui, ed, options) }))

	if options.Help != "" {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			tint := th.TextMuted

			if options.Invalid {
				tint = th.Danger
			}

			return layout.Inset{Top: 6}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: TextSub - 1, Color: tint, MaxLines: 3}, options.Help)
			})
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func fieldBox(gtx Context, ui *kit.Kit, ed *widget.Editor, options FieldOpts) Dimensions {
	th := ui.Th
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(FieldHeight))

	if !ed.SingleLine {
		size.Y = gtx.Dp(132)
	}

	area := image.Rectangle{Max: size}
	radius := gtx.Dp(th.Radius)
	focus := ui.Animated(gtx, kit.Key(ed, 0xe1), kit.B2F(gtx.Focused(ed)), kit.Normal)
	kit.RRect(gtx, area, radius, th.Field)
	line := kit.Lerp(th.FieldLine, th.TextFaint, focus)

	if options.Invalid {
		line = th.Danger
	}

	kit.Border(gtx, area, radius, 1, line)
	ui.FieldArea(gtx, ed, size)
	gtx.Constraints = layout.Exact(size)

	return layout.Inset{Left: 12, Right: 4}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				if ed.SingleLine {
					return centerY(gtx, func(gtx Context) Dimensions { return Editor(gtx, ui, ed, options.Hint, options.Mono) })
				}

				return layout.Inset{Top: 12, Bottom: 12}.Layout(gtx, func(gtx Context) Dimensions {
					return layout.NW.Layout(gtx, func(gtx Context) Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return Editor(gtx, ui, ed, options.Hint, options.Mono)
					})
				})
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if options.Trailing == nil {
					return Dimensions{}
				}

				return options.Trailing(gtx)
			}),
		)
	})
}

func Editor(gtx Context, ui *kit.Kit, ed *widget.Editor, hint string, mono bool) Dimensions {
	st := material.Editor(ui.Mat, ed, hint)
	st.Font = ui.Font(font.Normal)

	if mono {
		st.Font = font.Font{Typeface: fonts.Mono}
	}

	st.TextSize = TextBody
	st.Color = ui.Th.Text
	st.HintColor = ui.Th.TextFaint
	st.SelectionColor = theme.WithAlpha(ui.Th.Text, 0x30)
	return st.Layout(gtx)
}

func Search(gtx Context, ui *kit.Kit, ed *widget.Editor, hint string) Dimensions {
	th := ui.Th
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(44))
	area := image.Rectangle{Max: size}
	radius := gtx.Dp(th.Radius)
	kit.RRect(gtx, area, radius, th.Field)
	kit.Border(gtx, area, radius, 1, th.FieldLine)
	ui.FieldArea(gtx, ed, size)
	gtx.Constraints = layout.Exact(size)

	return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return icons.Search.Layout(gtx, 18, th.TextMuted) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				return centerY(gtx, func(gtx Context) Dimensions { return Editor(gtx, ui, ed, hint, false) })
			}),
		)
	})
}

func Button(gtx Context, ui *kit.Kit, clk *widget.Clickable, kind Kind, ic *icons.Icon, label string, enabled bool) Dimensions {
	th := ui.Th
	bg, fg, line := th.Accent, th.OnAccent, color.NRGBA{}
	weight := font.Bold

	switch kind {
	case Secondary:
		bg, fg, line, weight = color.NRGBA{}, th.Text, th.FieldLine, font.Medium
	case Destructive:
		bg, fg, line, weight = kit.Fade(th.Danger, 0.12), th.Danger, kit.Fade(th.Danger, 0.5), font.Medium
	case Quiet:
		bg, fg, weight = color.NRGBA{}, th.TextMuted, font.Medium
	}

	if !enabled {
		bg, fg = th.Field, th.TextFaint
		gtx = gtx.Disabled()
	}

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		Named(gtx, "")
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(ButtonHeight))
		area := image.Rectangle{Max: size}
		radius := size.Y / 2

		if clk.Pressed() {
			bg = kit.Lerp(bg, th.Pressed, 0.35)

			if kind == Primary {
				bg = th.AccentHover
			}
		}

		if bg.A > 0 {
			kit.RRect(gtx, area, radius, bg)
		}

		if line.A > 0 && enabled {
			kit.Border(gtx, area, radius, 1, line)
		}

		gtx.Constraints = layout.Exact(size)
		return layout.Center.Layout(gtx, func(gtx Context) Dimensions { return iconLabel(gtx, ui, ic, label, fg, weight) })
	})
}

func iconLabel(gtx Context, ui *kit.Kit, ic *icons.Icon, label string, fg color.NRGBA, weight font.Weight) Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			if ic == nil {
				return Dimensions{}
			}

			return layout.Inset{Right: 8}.Layout(gtx, func(gtx Context) Dimensions { return ic.Layout(gtx, 18, fg) })
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: TextBody, Color: fg, Weight: weight, MaxLines: 1}, label)
		}),
	)
}

func IconButton(gtx Context, ui *kit.Kit, clk *widget.Clickable, ic *icons.Icon, name string, fg color.NRGBA) Dimensions {
	th := ui.Th

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		Named(gtx, name)
		side := gtx.Dp(MinTouch)
		size := image.Pt(side, side)

		if clk.Pressed() {
			kit.RRect(gtx, image.Rectangle{Max: size}, side/2, th.Pressed)
		}

		gtx.Constraints = layout.Exact(size)
		return layout.Center.Layout(gtx, func(gtx Context) Dimensions { return ic.Layout(gtx, 20, fg) })
	})
}

type Segmented struct {
	Value int
	clks  []widget.Clickable
}

func (segmented *Segmented) Changed(gtx Context) bool {
	changed := false

	for index := range segmented.clks {
		if segmented.clks[index].Clicked(gtx) && segmented.Value != index {
			segmented.Value = index
			changed = true
		}
	}

	return changed
}

func (segmented *Segmented) Layout(gtx Context, ui *kit.Kit, labels []string) Dimensions {
	th := ui.Th

	if len(segmented.clks) != len(labels) {
		segmented.clks = make([]widget.Clickable, len(labels))
	}

	segmented.Changed(gtx)
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(FieldHeight))
	area := image.Rectangle{Max: size}
	radius := gtx.Dp(th.Radius)
	kit.RRect(gtx, area, radius, th.Field)
	kit.Border(gtx, area, radius, 1, th.FieldLine)
	gtx.Constraints = layout.Exact(size)
	children := make([]layout.FlexChild, len(labels))

	for index, label := range labels {
		children[index] = layout.Flexed(1, func(gtx Context) Dimensions {
			return segmented.clks[index].Layout(gtx, func(gtx Context) Dimensions {
				Choice(gtx, "", segmented.Value == index)
				gtx.Constraints.Min = gtx.Constraints.Max
				on := ui.Animated(gtx, kit.Key(&segmented.clks[index], 0xe2), kit.B2F(segmented.Value == index), kit.Normal)

				if on > 0 {
					in := image.Rectangle{Max: gtx.Constraints.Max}.Inset(gtx.Dp(3))
					kit.RRect(gtx, in, radius-gtx.Dp(3), kit.Fade(th.Selection, on))
					kit.Border(gtx, in, radius-gtx.Dp(3), 1, kit.Fade(th.FieldLine, on))
				}

				return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
					fg := kit.Lerp(th.TextMuted, th.Text, on)
					return ui.Label(gtx, kit.TextStyle{Size: TextSub, Color: fg, Weight: font.Medium, MaxLines: 1}, label)
				})
			})
		})
	}

	return layout.Flex{}.Layout(gtx, children...)
}

func Gap(dp unit.Dp) Widget { return kit.Gap(dp) }

func Fill(gtx Context, tint color.NRGBA) {
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	kit.Rect(gtx, image.Rectangle{Max: gtx.Constraints.Max}, tint)
}

func centerY(gtx Context, content Widget) Dimensions {
	height := gtx.Constraints.Max.Y
	nested := gtx
	nested.Constraints = layout.Constraints{Min: image.Pt(gtx.Constraints.Max.X, 0), Max: image.Pt(gtx.Constraints.Max.X, height)}
	rec := op.Record(gtx.Ops)
	dims := content(nested)
	call := rec.Stop()
	defer op.Offset(image.Pt(0, (height-dims.Size.Y)/2)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
}
