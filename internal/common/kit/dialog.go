package kit

import (
	"image"

	"gioui.org/f32"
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

	"github.com/northlighthq/windgate/internal/common/icons"
)

type Dialog struct {
	Docked bool

	close  widget.Clickable
	list   layout.List
	card   bool
	appear Anim
}

type DialogOpts struct {
	Title    string
	Subtitle string
	Width    unit.Dp
	Body     Widget
	Footer   Widget
}

func (ui *Kit) dialogTitle(gtx Context, dialogOpts DialogOpts, size unit.Sp) Dimensions {
	th := ui.Th

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, TextStyle{Size: size, Weight: font.SemiBold}, dialogOpts.Title)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if dialogOpts.Subtitle == "" {
				return Dimensions{}
			}

			return layout.Inset{Top: 4}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, dialogOpts.Subtitle)
			})
		}),
	)
}

func (ui *Kit) Dialog(gtx Context, dialog *Dialog, dialogOpts DialogOpts) bool {
	th := ui.Th
	closed := dialog.close.Clicked(gtx)

	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})

		if !ok {
			break
		}

		if keyEvent, ok := ev.(key.Event); ok && keyEvent.State == key.Press {
			closed = true
		}
	}

	if dialog.Docked {
		ui.dockedDialog(gtx, dialog, dialogOpts)
		return closed
	}

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: dialog, Kinds: pointer.Press})

		if !ok {
			break
		}

		if pointerEvent, ok := ev.(pointer.Event); ok && pointerEvent.Buttons.Contain(pointer.ButtonPrimary) {
			closed = true
		}
	}

	size := gtx.Constraints.Max

	if !dialog.appear.init {
		dialog.appear.Set(0)
	}

	progress := dialog.appear.Animate(gtx, 1, dialogIn)

	if ui.Exit > 0 {
		progress = 1 - EaseIn(1-ui.Exit)
	}
	Rect(gtx, image.Rectangle{Max: size}, Fade(th.Scrim, progress))

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, dialog)
	area.Pop()

	width := dialogOpts.Width

	if width == 0 {
		width = 480
	}

	gtx.Constraints = layout.Exact(size)
	layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		span := min(gtx.Dp(width), size.X-gtx.Dp(32))
		gtx.Constraints = layout.Constraints{Min: image.Pt(span, 0), Max: image.Pt(span, size.Y-gtx.Dp(48))}

		rec := op.Record(gtx.Ops)
		dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Left: 24, Right: 14, Top: 18, Bottom: 4}.Layout(gtx, func(gtx Context) Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx Context) Dimensions {
							return ui.dialogTitle(gtx, dialogOpts, th.TextSizeLarge+1)
						}),
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.IconButton(gtx, &dialog.close, icons.Close, false)
						}),
					)
				})
			}),
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Left: 24, Right: 24, Top: 10, Bottom: 18}.Layout(gtx, dialogOpts.Body)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if dialogOpts.Footer == nil {
					return Dimensions{}
				}

				return layout.Inset{Left: 24, Right: 24, Top: 4, Bottom: 20}.Layout(gtx, func(gtx Context) Dimensions {
					return layout.E.Layout(gtx, dialogOpts.Footer)
				})
			}),
		)
		call := rec.Stop()

		center := f32.Pt(float32(dims.Size.X)/2, float32(dims.Size.Y)/2)
		scale := 0.95 + 0.05*progress
		tr := f32.Affine2D{}.Scale(center, f32.Pt(scale, scale)).Offset(f32.Pt(0, float32(gtx.Dp(10))*(1-progress)))
		aff := op.Affine(tr).Push(gtx.Ops)
		opacity := paint.PushOpacity(gtx.Ops, progress)

		radius := gtx.Dp(th.RadiusLarge + 4)
		bounds := image.Rectangle{Max: dims.Size}
		ui.SurfaceRect(gtx, bounds, radius, th.Popup, true)
		area := clip.Rect(bounds).Push(gtx.Ops)
		event.Op(gtx.Ops, &dialog.card)
		area.Pop()
		call.Add(gtx.Ops)

		opacity.Pop()
		aff.Pop()
		return dims
	})

	return closed
}

func Buttons(ws ...Widget) Widget {
	return func(gtx Context) Dimensions {
		gap := gtx.Dp(8)
		total := gap * (len(ws) - 1)
		measure := gtx
		measure.Constraints.Min = image.Point{}

		for _, content := range ws {
			macro := op.Record(gtx.Ops)
			total += content(measure).Size.X
			macro.Stop()
		}

		if total <= gtx.Constraints.Max.X {
			children := make([]layout.FlexChild, 0, len(ws)*2)

			for index, content := range ws {
				if index > 0 {
					children = append(children, layout.Rigid(Gap(8)))
				}

				children = append(children, layout.Rigid(content))
			}

			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		}

		children := make([]layout.FlexChild, 0, len(ws)*2)

		for index := len(ws) - 1; index >= 0; index-- {
			content := ws[index]

			if index < len(ws)-1 {
				children = append(children, layout.Rigid(Gap(8)))
			}

			children = append(children, layout.Rigid(func(gtx Context) Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return content(gtx)
			}))
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (ui *Kit) dockedDialog(gtx Context, dialog *Dialog, dialogOpts DialogOpts) Dimensions {
	th := ui.Th

	if !dialog.appear.init {
		dialog.appear.Set(0)
	}

	progress := dialog.appear.Animate(gtx, 1, Normal)
	size := gtx.Constraints.Max
	defer paint.PushOpacity(gtx.Ops, progress).Pop()

	ui.narrow = true
	defer func() { ui.narrow = false }()

	dialog.list.Axis = layout.Vertical
	gtx.Constraints = layout.Exact(size)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 12, Right: 4, Top: 4, Bottom: 16}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx Context) Dimensions {
						return ui.dialogTitle(gtx, dialogOpts, th.TextSizeLarge)
					}),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.IconButtonSized(gtx, &dialog.close, icons.Close, false, 28, 16, th.TextMuted)
					}),
				)
			})
		}),
		layout.Flexed(1, func(gtx Context) Dimensions {
			return dialog.list.Layout(gtx, 1, func(gtx Context, _ int) Dimensions {
				return layout.Inset{Left: 12, Right: 12, Bottom: 12}.Layout(gtx, dialogOpts.Body)
			})
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if dialogOpts.Footer == nil {
				return Dimensions{}
			}

			fade := gtx.Dp(dockedFooterFade)
			shade := clip.Rect{Min: image.Pt(0, -fade), Max: image.Pt(gtx.Constraints.Max.X, 0)}.Push(gtx.Ops)
			paint.LinearGradientOp{Stop1: f32.Pt(0, float32(-fade)), Color1: Fade(th.Editor, 0), Stop2: f32.Pt(0, 0), Color2: th.Editor}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			shade.Pop()

			dims := layout.Inset{Left: 12, Right: 12, Top: 12, Bottom: 12}.Layout(gtx, func(gtx Context) Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.E.Layout(gtx, dialogOpts.Footer)
			})
			Rect(gtx, image.Rect(0, 0, dims.Size.X, gtx.Dp(1)), th.Divider)
			return dims
		}),
	)
}

const dockedFooterFade = unit.Dp(18)

func (ui *Kit) Narrow() bool { return ui.narrow }
