package kit

import (
	"image"
	"image/color"
	"time"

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

const (
	menuWidth    = unit.Dp(220)
	menuItemH    = unit.Dp(28)
	menuIndent   = unit.Dp(16)
	catcherReach = 1 << 14
)

type MenuItem struct {
	Label    string
	Icon     *icons.Icon
	Shortcut string
	Danger   bool
	Disabled bool
	Checked  bool
	Depth    int
}

func Separator() MenuItem {
	return MenuItem{}
}

const (
	menuGrow  = 220 * time.Millisecond
	menuFade  = 160 * time.Millisecond
	dialogIn  = 260 * time.Millisecond
	menuScale = 0.94
)

type Menu struct {
	Items     []MenuItem
	Width     unit.Dp
	MaxHeight unit.Dp

	list       layout.List
	open       bool
	pos        image.Point
	clks       []widget.Clickable
	chosen     int
	picked     bool
	appear     Anim
	focused    bool
	focusTries int
	active     int
	origin     image.Point
	known      bool
	size       image.Point
	card       bool
}

func (m *Menu) Open(items []MenuItem, pos image.Point) {
	m.Items = items
	m.pos = pos
	m.open = true
	m.picked = false
	m.appear.Set(0)
	m.active = -1
	m.known = false
	m.focused = false
	m.focusTries = 0
	m.list = layout.List{Axis: layout.Vertical}
	m.clks = make([]widget.Clickable, len(items))
}

func (m *Menu) IsOpen() bool {
	return m.open
}

func (m *Menu) Close() {
	m.open = false
}

func (m *Menu) Chosen() (int, bool) {
	if !m.picked {
		return 0, false
	}

	m.picked = false
	return m.chosen, true
}

func (k *Kit) Menu(gtx C, m *Menu) {
	if !m.open {
		if t := m.appear.Leave(gtx, 0, menuFade); t > 0 {
			k.drawMenu(gtx.Disabled(), m, t, false)
		}

		return
	}

	for i := range m.clks {
		if m.clks[i].Clicked(gtx) && !m.Items[i].Disabled && m.Items[i].Label != "" {
			m.chosen = i
			m.picked = true
			m.open = false
			return
		}
	}

	for {
		ev, ok := gtx.Event(
			pointer.Filter{Target: m, Kinds: pointer.Press | pointer.Move | pointer.Enter},
			key.FocusFilter{Target: m},
			key.Filter{Focus: m, Name: key.NameEscape},
			key.Filter{Focus: m, Name: key.NameUpArrow},
			key.Filter{Focus: m, Name: key.NameDownArrow},
			key.Filter{Focus: m, Name: key.NameReturn},
			key.Filter{Focus: m, Name: key.NameEnter},
		)

		if !ok {
			break
		}

		switch e := ev.(type) {
		case pointer.Event:
			if e.Kind == pointer.Press {
				m.open = false
				return
			}

			if !m.known {
				m.origin = k.pointer.Sub(e.Position).Round()
				m.known = true
			}
		case key.Event:
			if e.State != key.Press {
				continue
			}

			switch e.Name {
			case key.NameUpArrow:
				m.step(-1)
			case key.NameDownArrow:
				m.step(1)
			case key.NameReturn, key.NameEnter:
				if m.active >= 0 {
					m.chosen, m.picked, m.open = m.active, true, false
					return
				}
			default:
				m.open = false
				return
			}
		}
	}

	if gtx.Focused(m) {
		m.focused = true
	} else if !m.focused && m.focusTries < 4 {
		gtx.Execute(key.FocusCmd{Tag: m})
		m.focusTries++
		gtx.Execute(op.InvalidateCmd{})
	}

	k.drawMenu(gtx, m, m.appear.Animate(gtx, 1, menuGrow), true)
}

func (k *Kit) drawMenu(gtx C, m *Menu, t float32, live bool) {
	rec := op.Record(gtx.Ops)

	if live {
		area := clip.Rect{Min: image.Pt(-catcherReach, -catcherReach), Max: image.Pt(catcherReach, catcherReach)}.Push(gtx.Ops)
		event.Op(gtx.Ops, m)
		area.Pop()
	}

	pos := k.clampMenu(gtx, m)
	pivot := f32.Point{}
	lift := float32(-gtx.Dp(6)) * (1 - t)

	if pos.X < m.pos.X {
		pivot.X = float32(m.size.X)
	}

	if pos.Y < m.pos.Y {
		pivot.Y = float32(m.size.Y)
		lift = -lift
	}

	scale := menuScale + (1-menuScale)*t
	off := op.Offset(pos).Push(gtx.Ops)
	grow := op.Affine(f32.Affine2D{}.Scale(pivot, f32.Pt(scale, scale)).Offset(f32.Pt(0, lift))).Push(gtx.Ops)
	opacity := paint.PushOpacity(gtx.Ops, min(t*1.4, 1))
	m.size = k.menuCard(gtx, m).Size
	opacity.Pop()
	grow.Pop()
	off.Pop()

	op.Defer(gtx.Ops, rec.Stop())
}

func (k *Kit) menuCard(gtx C, m *Menu) D {
	th := k.Th
	width := m.Width

	if width == 0 {
		width = menuWidth
	}

	gtx.Constraints = layout.Constraints{Min: image.Pt(gtx.Dp(width), 0), Max: image.Pt(gtx.Dp(width), 1<<20)}

	if m.MaxHeight > 0 {
		gtx.Constraints.Max.Y = gtx.Dp(m.MaxHeight)
	}

	iconColumn := false

	for _, it := range m.Items {
		iconColumn = iconColumn || it.Icon != nil
	}

	rec := op.Record(gtx.Ops)
	dims := layout.UniformInset(6).Layout(gtx, func(gtx C) D {
		if m.MaxHeight > 0 {
			return m.list.Layout(gtx, len(m.Items), func(gtx C, i int) D {
				return k.menuItem(gtx, &m.clks[i], m.Items[i], m.active == i, iconColumn)
			})
		}

		children := make([]layout.FlexChild, len(m.Items))

		for i := range m.Items {
			children[i] = layout.Rigid(func(gtx C) D {
				return k.menuItem(gtx, &m.clks[i], m.Items[i], m.active == i, iconColumn)
			})
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	call := rec.Stop()

	radius := gtx.Dp(th.RadiusLarge)
	r := image.Rectangle{Max: dims.Size}
	k.SurfaceRect(gtx, r, radius, th.Popup, true)

	area := clip.Rect(r).Push(gtx.Ops)
	event.Op(gtx.Ops, &m.card)
	area.Pop()

	call.Add(gtx.Ops)
	return dims
}

func (k *Kit) menuItem(gtx C, clk *widget.Clickable, it MenuItem, active, iconColumn bool) D {
	th := k.Th

	if it.Label == "" {
		return layout.Inset{Top: 4, Bottom: 4, Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
			return k.Divider(gtx, false)
		})
	}

	return clk.Layout(gtx, func(gtx C) D {
		h := gtx.Dp(menuItemH)
		gtx.Constraints.Min.Y = h
		fg := th.Text

		if it.Danger {
			fg = th.Danger
		}

		if it.Disabled {
			fg = th.TextFaint
		}

		hv := k.Hover(gtx, Key(clk, keyHover), (clk.Hovered() || active) && !it.Disabled)
		bg := Fade(th.Selection, hv)

		if hv > 0 && !it.Disabled && !it.Danger {
			fg = Lerp(fg, th.Text, hv)
		}

		dims := Background(gtx, bg, th.RadiusSmall, func(gtx C) D {
			gtx.Constraints.Min.Y = h
			return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						if it.Depth == 0 {
							return D{}
						}

						return layout.Inset{Left: menuIndent * unit.Dp(it.Depth-1), Right: 6}.Layout(gtx, func(gtx C) D {
							return icons.Nested.Layout(gtx, 14, th.TextFaint)
						})
					}),
					layout.Rigid(func(gtx C) D {
						if !iconColumn {
							return D{}
						}

						col := image.Pt(gtx.Dp(24), 0)

						if it.Icon != nil {
							col.Y = it.Icon.Layout(gtx, 16, fg).Size.Y
						}

						return D{Size: col}
					}),
					layout.Flexed(1, func(gtx C) D {
						gtx.Constraints.Min.Y = h
						return layout.W.Layout(gtx, func(gtx C) D {
							style := TextStyle{Color: fg}

							if it.Checked {
								style.Weight = font.Medium
							}

							return k.Label(gtx, style, it.Label)
						})
					}),
					layout.Rigid(func(gtx C) D {
						if it.Checked {
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx C) D {
								return icons.Check.Layout(gtx, 16, th.Accent)
							})
						}

						if it.Shortcut == "" {
							return D{}
						}

						return k.Kbd(gtx, it.Shortcut)
					}),
				)
			})
		})

		if !it.Disabled {
			Cursor(gtx, dims.Size, pointer.CursorPointer)
		}

		return dims
	})
}

func (k *Kit) shadow(gtx C, size image.Point, radius int) {
	base := color.NRGBA{A: 0x1c}

	if !k.Th.Dark {
		base = color.NRGBA{A: 0x0a}
	}

	for i := 1; i <= 3; i++ {
		d := gtx.Dp(unit.Dp(i * 3))
		r := image.Rect(d/3, d/2, size.X-d/3, size.Y+d)
		RRect(gtx, r, radius+d/2, base)
	}
}

func (m *Menu) step(dir int) {
	n := len(m.Items)

	if n == 0 {
		return
	}

	i := m.active

	if i < 0 && dir < 0 {
		i = n
	}

	for range n {
		i = (i + dir + n) % n

		if it := m.Items[i]; it.Label != "" && !it.Disabled {
			m.active = i

			if p := m.list.Position; i < p.First || i >= p.First+p.Count-1 {
				m.list.ScrollTo(i)
			}

			return
		}
	}
}

func (k *Kit) clampMenu(gtx C, m *Menu) image.Point {
	pos := m.pos

	if !m.known || m.size == (image.Point{}) {
		return pos
	}

	margin := gtx.Dp(8)
	g := m.origin.Add(pos)

	if over := g.X + m.size.X - (k.window.X - margin); over > 0 {
		pos.X -= over
	}

	if g := m.origin.X + pos.X; g < margin {
		pos.X += margin - g
	}

	if g.Y+m.size.Y > k.window.Y-margin {
		pos.Y = max(pos.Y-m.size.Y-gtx.Dp(36), margin-m.origin.Y)
	}

	return pos
}
