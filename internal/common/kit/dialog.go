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
	Body     W
	Footer   W
}

func (k *Kit) dialogTitle(gtx C, o DialogOpts, size unit.Sp) D {
	th := k.Th

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return k.Label(gtx, TextStyle{Size: size, Weight: font.SemiBold}, o.Title)
		}),
		layout.Rigid(func(gtx C) D {
			if o.Subtitle == "" {
				return D{}
			}

			return layout.Inset{Top: 4}.Layout(gtx, func(gtx C) D {
				return k.Label(gtx, TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, o.Subtitle)
			})
		}),
	)
}

func (k *Kit) Dialog(gtx C, d *Dialog, o DialogOpts) bool {
	th := k.Th
	closed := d.close.Clicked(gtx)

	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})

		if !ok {
			break
		}

		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			closed = true
		}
	}

	if d.Docked {
		k.dockedDialog(gtx, d, o)
		return closed
	}

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: d, Kinds: pointer.Press})

		if !ok {
			break
		}

		if e, ok := ev.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonPrimary) {
			closed = true
		}
	}

	size := gtx.Constraints.Max

	if !d.appear.init {
		d.appear.Set(0)
	}

	t := d.appear.Animate(gtx, 1, dialogIn)

	if k.Exit > 0 {
		t = 1 - EaseIn(1-k.Exit)
	}
	Rect(gtx, image.Rectangle{Max: size}, Fade(th.Scrim, t))

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, d)
	area.Pop()

	width := o.Width

	if width == 0 {
		width = 480
	}

	gtx.Constraints = layout.Exact(size)
	layout.Center.Layout(gtx, func(gtx C) D {
		w := min(gtx.Dp(width), size.X-gtx.Dp(32))
		gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, size.Y-gtx.Dp(48))}

		rec := op.Record(gtx.Ops)
		dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 24, Right: 14, Top: 18, Bottom: 4}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx C) D {
							return k.dialogTitle(gtx, o, th.TextSizeLarge+1)
						}),
						layout.Rigid(func(gtx C) D {
							return k.IconButton(gtx, &d.close, icons.Close, false)
						}),
					)
				})
			}),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Left: 24, Right: 24, Top: 10, Bottom: 18}.Layout(gtx, o.Body)
			}),
			layout.Rigid(func(gtx C) D {
				if o.Footer == nil {
					return D{}
				}

				return layout.Inset{Left: 24, Right: 24, Top: 4, Bottom: 20}.Layout(gtx, func(gtx C) D {
					return layout.E.Layout(gtx, o.Footer)
				})
			}),
		)
		call := rec.Stop()

		center := f32.Pt(float32(dims.Size.X)/2, float32(dims.Size.Y)/2)
		s := 0.95 + 0.05*t
		tr := f32.Affine2D{}.Scale(center, f32.Pt(s, s)).Offset(f32.Pt(0, float32(gtx.Dp(10))*(1-t)))
		aff := op.Affine(tr).Push(gtx.Ops)
		opacity := paint.PushOpacity(gtx.Ops, t)

		radius := gtx.Dp(th.RadiusLarge + 4)
		r := image.Rectangle{Max: dims.Size}
		k.SurfaceRect(gtx, r, radius, th.Popup, true)
		area := clip.Rect(r).Push(gtx.Ops)
		event.Op(gtx.Ops, &d.card)
		area.Pop()
		call.Add(gtx.Ops)

		opacity.Pop()
		aff.Pop()
		return dims
	})

	return closed
}

func Buttons(ws ...W) W {
	return func(gtx C) D {
		gap := gtx.Dp(8)
		total := gap * (len(ws) - 1)
		measure := gtx
		measure.Constraints.Min = image.Point{}

		for _, w := range ws {
			m := op.Record(gtx.Ops)
			total += w(measure).Size.X
			m.Stop()
		}

		if total <= gtx.Constraints.Max.X {
			children := make([]layout.FlexChild, 0, len(ws)*2)

			for i, w := range ws {
				if i > 0 {
					children = append(children, layout.Rigid(Gap(8)))
				}

				children = append(children, layout.Rigid(w))
			}

			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		}

		children := make([]layout.FlexChild, 0, len(ws)*2)

		for i := len(ws) - 1; i >= 0; i-- {
			w := ws[i]

			if i < len(ws)-1 {
				children = append(children, layout.Rigid(Gap(8)))
			}

			children = append(children, layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return w(gtx)
			}))
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (k *Kit) dockedDialog(gtx C, d *Dialog, o DialogOpts) D {
	th := k.Th

	if !d.appear.init {
		d.appear.Set(0)
	}

	t := d.appear.Animate(gtx, 1, Normal)
	size := gtx.Constraints.Max
	defer paint.PushOpacity(gtx.Ops, t).Pop()

	k.narrow = true
	defer func() { k.narrow = false }()

	d.list.Axis = layout.Vertical
	gtx.Constraints = layout.Exact(size)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 12, Right: 4, Top: 4, Bottom: 16}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						return k.dialogTitle(gtx, o, th.TextSizeLarge)
					}),
					layout.Rigid(func(gtx C) D {
						return k.IconButtonSized(gtx, &d.close, icons.Close, false, 28, 16, th.TextMuted)
					}),
				)
			})
		}),
		layout.Flexed(1, func(gtx C) D {
			return d.list.Layout(gtx, 1, func(gtx C, _ int) D {
				return layout.Inset{Left: 12, Right: 12, Bottom: 12}.Layout(gtx, o.Body)
			})
		}),
		layout.Rigid(func(gtx C) D {
			if o.Footer == nil {
				return D{}
			}

			fade := gtx.Dp(dockedFooterFade)
			shade := clip.Rect{Min: image.Pt(0, -fade), Max: image.Pt(gtx.Constraints.Max.X, 0)}.Push(gtx.Ops)
			paint.LinearGradientOp{Stop1: f32.Pt(0, float32(-fade)), Color1: Fade(th.Editor, 0), Stop2: f32.Pt(0, 0), Color2: th.Editor}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			shade.Pop()

			dims := layout.Inset{Left: 12, Right: 12, Top: 12, Bottom: 12}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.E.Layout(gtx, o.Footer)
			})
			Rect(gtx, image.Rect(0, 0, dims.Size.X, gtx.Dp(1)), th.Divider)
			return dims
		}),
	)
}

const dockedFooterFade = unit.Dp(18)

func (k *Kit) Narrow() bool { return k.narrow }
