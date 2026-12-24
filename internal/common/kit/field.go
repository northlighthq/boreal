package kit

import (
	"image"
	"image/color"

	"gioui.org/font"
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

	"github.com/northlighthq/windgate/internal/common/fonts"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/theme"
)

type FieldOpts struct {
	Hint     string
	Icon     *icons.Icon
	Mono     bool
	Invalid  bool
	Trailing Widget
}

func (ui *Kit) Field(gtx Context, ed *widget.Editor, fieldOpts FieldOpts) Dimensions {
	th := ui.Th
	height := gtx.Dp(th.FieldHeight)
	radius := gtx.Dp(th.Radius)
	focus := ui.Animated(gtx, Key(ed, keyFocus), B2F(gtx.Focused(ed)), Normal)

	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height
	width := gtx.Constraints.Max.X

	if gtx.Constraints.Min.X > 0 {
		width = max(gtx.Constraints.Min.X, 0)
	}

	size := image.Pt(width, height)
	area := image.Rectangle{Max: size}

	accent := th.TextFaint

	if fieldOpts.Invalid {
		accent = th.Danger
		focus = max(focus, 0.8)
	}

	RRect(gtx, area, radius, th.Field)
	ui.FieldArea(gtx, ed, size)

	gtx.Constraints = layout.Exact(size)
	layout.Inset{Left: 10, Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				if fieldOpts.Icon == nil {
					return Dimensions{}
				}

				return layout.Inset{Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
					return fieldOpts.Icon.Layout(gtx, 16, Lerp(th.TextFaint, th.TextMuted, focus))
				})
			}),
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = height
				return layout.W.Layout(gtx, func(gtx Context) Dimensions {
					gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)

					if !gtx.Focused(ed) && ui.Redact != nil {
						text := ed.Text()
						shown := ui.Redact(text)

						if shown != text {
							hidden := paint.PushOpacity(gtx.Ops, 0)
							dims := ui.Editor(gtx, ed, fieldOpts.Hint, fieldOpts.Mono)
							hidden.Pop()
							ui.Label(gtx, TextStyle{Mono: fieldOpts.Mono, MaxLines: 1}, shown)
							return dims
						}
					}

					return ui.Editor(gtx, ed, fieldOpts.Hint, fieldOpts.Mono)
				})
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if fieldOpts.Trailing == nil {
					return Dimensions{}
				}

				return fieldOpts.Trailing(gtx)
			}),
		)
	})

	Border(gtx, area, radius, 1, Lerp(th.FieldLine, accent, focus))
	return Dimensions{Size: size}
}

type fieldArea struct {
	ed *widget.Editor
}

func (ui *Kit) FieldArea(gtx Context, ed *widget.Editor, size image.Point) {
	tag := fieldArea{ed}

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press})

		if !ok {
			break
		}

		if pointerEvent, ok := ev.(pointer.Event); ok && (pointerEvent.Source == pointer.Touch || pointerEvent.Buttons.Contain(pointer.ButtonPrimary)) {
			gtx.Execute(key.FocusCmd{Tag: ed})
			ed.SetCaret(ed.Len(), ed.Len())
		}
	}

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	pointer.CursorText.Add(gtx.Ops)
	event.Op(gtx.Ops, tag)
}

func (ui *Kit) LabeledField(gtx Context, label string, ed *widget.Editor, fieldOpts FieldOpts) Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextMuted, Weight: font.Medium}, label)
			})
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Field(gtx, ed, fieldOpts)
		}),
	)
}

func (ui *Kit) FormRow(gtx Context, label string, labelWidth unit.Dp, content Widget) Dimensions {
	if ui.narrow {
		if label == "" {
			return content(gtx)
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextMuted, Weight: font.Medium}, label)
				})
			}),
			layout.Rigid(content),
		)
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(labelWidth)
			gtx.Constraints.Max.X = gtx.Constraints.Min.X
			return ui.Label(gtx, TextStyle{Color: ui.Th.TextMuted}, label)
		}),
		layout.Flexed(1, content),
	)
}

const (
	toggleOffMix   = 0.4
	toggleHoverMix = 0.3
)

func (ui *Kit) Toggle(gtx Context, toggle *widget.Bool) Dimensions {
	th := ui.Th
	progress := ui.Animated(gtx, Key(toggle, keyActive), B2F(toggle.Value), Normal)
	hv := ui.Hover(gtx, Key(toggle, keyHover), toggle.Hovered())

	return toggle.Layout(gtx, func(gtx Context) Dimensions {
		width, height := gtx.Dp(36), gtx.Dp(20)
		bg := Lerp(Lerp(th.FieldLine, th.TextFaint, toggleOffMix+hv*toggleHoverMix), th.Accent, progress)
		RRect(gtx, image.Rect(0, 0, width, height), height/2, bg)

		pad := gtx.Dp(3)
		knob := height - 2*pad
		x := pad + int(float32(width-knob-2*pad)*progress)
		knobOff := th.Text

		if !th.Dark {
			knobOff = th.Editor
		}

		RRect(gtx, image.Rect(x, pad, x+knob, pad+knob), knob/2, Lerp(knobOff, th.OnAccent, progress))
		Cursor(gtx, image.Pt(width, height), pointer.CursorPointer)
		return Dimensions{Size: image.Pt(width, height)}
	})
}

func (ui *Kit) Checkbox(gtx Context, toggle *widget.Bool, label string) Dimensions {
	th := ui.Th
	progress := ui.Animated(gtx, Key(toggle, keyActive), B2F(toggle.Value), Fast)

	return toggle.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				size := gtx.Dp(18)
				area := image.Rect(0, 0, size, size)
				RRect(gtx, area, gtx.Dp(5), Lerp(th.Field, th.Accent, progress))
				Border(gtx, area, gtx.Dp(5), 1, Lerp(th.FieldLine, th.Accent, progress))

				if progress > 0 {
					icons.Check.Layout(gtx, 18, Fade(th.OnAccent, progress))
				}

				return Dimensions{Size: image.Pt(size, size)}
			}),
			layout.Rigid(Gap(10)),
			layout.Rigid(func(gtx Context) Dimensions { return ui.Text(gtx, label) }),
		)
	})
}

type Segmented struct {
	Value int
	clks  []widget.Clickable
}

func (segmented *Segmented) Update(gtx Context) bool {
	changed := false

	for index := range segmented.clks {
		if segmented.clks[index].Clicked(gtx) && segmented.Value != index {
			segmented.Value = index
			changed = true
		}
	}

	return changed
}

func (ui *Kit) Segmented(gtx Context, segmented *Segmented, options []string) Dimensions {
	th := ui.Th

	if len(segmented.clks) != len(options) {
		segmented.clks = make([]widget.Clickable, len(options))
	}

	segmented.Update(gtx)

	height := gtx.Dp(th.FieldHeight)
	radius := gtx.Dp(th.Radius)
	pad := gtx.Dp(3)

	xs := make([]int, len(options)+1)
	rec := op.Record(gtx.Ops)

	x := pad
	children := make([]layout.FlexChild, len(options))
	equal, spare := 0, 0

	if ui.narrow {
		room := gtx.Constraints.Max.X - 2*pad
		equal, spare = room/len(options), room%len(options)
	}

	for index, opt := range options {
		children[index] = layout.Rigid(func(gtx Context) Dimensions {
			if equal > 0 {
				width := equal

				if index < spare {
					width++
				}

				gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
			}

			dims := segmented.clks[index].Layout(gtx, func(gtx Context) Dimensions {
				selected := segmented.Value == index
				hv := ui.Hover(gtx, Key(&segmented.clks[index], keyHover), segmented.clks[index].Hovered())
				on := ui.Animated(gtx, Key(&segmented.clks[index], keyActive), B2F(selected), Normal)
				fg := Lerp(Lerp(th.TextMuted, th.Text, hv), th.Text, on)
				gtx.Constraints.Min.Y = height
				padX := unit.Dp(14)

				if ui.narrow {
					padX = 9
				}

				dims := layout.Inset{Left: padX, Right: padX}.Layout(gtx, func(gtx Context) Dimensions {
					return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
						return ui.Label(gtx, TextStyle{Color: fg, Weight: font.Medium}, opt)
					})
				})
				Cursor(gtx, dims.Size, pointer.CursorPointer)
				return dims
			})
			xs[index] = x
			x += dims.Size.X
			xs[index+1] = x
			return dims
		})
	}

	gtx.Constraints.Min.X = 0
	off := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
	inner := layout.Flex{}.Layout(gtx, children...)
	off.Pop()
	call := rec.Stop()

	size := image.Pt(inner.Size.X+2*pad, inner.Size.Y)
	area := image.Rectangle{Max: size}
	pillFill, line := th.Selection, th.FieldLine

	trackLine := line

	if th.Chrome.Glass {
		pillFill, line, trackLine = th.GlassRaisedHover, color.NRGBA{}, th.FieldLine
	}

	if th.Chrome.Glass && !th.Dark {
		pillFill = th.GlassRaised
	}

	RRect(gtx, area, radius, th.Field)
	Border(gtx, area, radius, 1, trackLine)

	if segmented.Value >= 0 && segmented.Value < len(options) {
		px := ui.Animated(gtx, Key(segmented, keyPos), float32(xs[segmented.Value]), Normal)
		pw := ui.Animated(gtx, Key(segmented, keyWidth), float32(xs[segmented.Value+1]-xs[segmented.Value]), Normal)
		pill := image.Rect(int(px), pad, int(px+pw), size.Y-pad)
		RRect(gtx, pill, radius-pad, pillFill)
		Border(gtx, pill, radius-pad, 1, line)
	}

	call.Add(gtx.Ops)
	return Dimensions{Size: size}
}

func (ui *Kit) Editor(gtx Context, ed *widget.Editor, hint string, mono bool) Dimensions {
	st := material.Editor(ui.Mat, ed, hint)
	st.Font = ui.Font(font.Normal)

	if mono {
		st.Font = font.Font{Typeface: fonts.Mono}
	}

	st.TextSize = ui.Th.TextSize
	st.Color = ui.Th.Text
	st.HintColor = ui.Th.TextFaint
	st.SelectionColor = theme.WithAlpha(ui.Th.Text, 0x30)
	return st.Layout(gtx)
}
