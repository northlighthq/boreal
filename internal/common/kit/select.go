package kit

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/northlighthq/windgate/internal/common/icons"
)

type Select struct {
	Value int
	btn   widget.Clickable
	menu  Menu
}

func (s *Select) Update(gtx C) bool {
	if i, ok := s.menu.Chosen(); ok && i != s.Value {
		s.Value = i
		return true
	}

	return false
}

type Option struct {
	Label string
	Icon  *icons.Icon
}

func (k *Kit) Select(gtx C, s *Select, options []string) D {
	opts := make([]Option, len(options))

	for i, o := range options {
		opts[i].Label = o
	}

	return k.SelectOptions(gtx, s, opts)
}

func (k *Kit) SelectOptions(gtx C, s *Select, options []Option) D {
	th := k.Th
	s.Update(gtx)

	if s.btn.Clicked(gtx) {
		items := make([]MenuItem, len(options))

		for i, o := range options {
			items[i] = MenuItem{Label: o.Label, Icon: o.Icon, Checked: i == s.Value}
		}

		s.menu.Open(items, image.Pt(0, gtx.Dp(th.FieldHeight)+gtx.Dp(2)))
	}

	var current Option

	if s.Value >= 0 && s.Value < len(options) {
		current = options[s.Value]
	}

	dims := s.btn.Layout(gtx, func(gtx C) D {
		h := gtx.Dp(th.FieldHeight)
		w := gtx.Constraints.Max.X

		if gtx.Constraints.Min.X > 0 {
			w = gtx.Constraints.Min.X
		}

		size := image.Pt(w, h)
		r := image.Rectangle{Max: size}
		RRect(gtx, r, gtx.Dp(th.RadiusSmall), th.Field)

		line := th.FieldLine

		if s.menu.IsOpen() {
			line = th.TextFaint
		}

		Border(gtx, r, gtx.Dp(th.RadiusSmall), 1, line)

		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 8, Right: 4}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if current.Icon == nil {
						return D{}
					}

					return layout.Inset{Right: 8}.Layout(gtx, func(gtx C) D {
						return current.Icon.Layout(gtx, 16, th.TextMuted)
					})
				}),
				layout.Flexed(1, func(gtx C) D {
					gtx.Constraints.Min.Y = h
					return layout.W.Layout(gtx, func(gtx C) D {
						return k.Label(gtx, TextStyle{}, current.Label)
					})
				}),
				layout.Rigid(func(gtx C) D {
					return icons.ExpandMore.Layout(gtx, 18, th.TextMuted)
				}),
			)
		})
		Cursor(gtx, size, pointer.CursorPointer)
		return D{Size: size}
	})

	s.menu.Width = unit.Dp(float32(dims.Size.X) / gtx.Metric.PxPerDp)
	k.Menu(gtx, &s.menu)
	return dims
}
