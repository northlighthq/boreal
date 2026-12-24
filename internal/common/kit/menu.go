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

func (menu *Menu) Open(items []MenuItem, pos image.Point) {
	menu.Items = items
	menu.pos = pos
	menu.open = true
	menu.picked = false
	menu.appear.Set(0)
	menu.active = -1
	menu.known = false
	menu.focused = false
	menu.focusTries = 0
	menu.list = layout.List{Axis: layout.Vertical}
	menu.clks = make([]widget.Clickable, len(items))
}

func (menu *Menu) IsOpen() bool {
	return menu.open
}

func (menu *Menu) Close() {
	menu.open = false
}

func (menu *Menu) Chosen() (int, bool) {
	if !menu.picked {
		return 0, false
	}

	menu.picked = false
	return menu.chosen, true
}

func (ui *Kit) Menu(gtx Context, menu *Menu) {
	if !menu.open {
		if leave := menu.appear.Leave(gtx, 0, menuFade); leave > 0 {
			ui.drawMenu(gtx.Disabled(), menu, leave, false)
		}

		return
	}

	for index := range menu.clks {
		if menu.clks[index].Clicked(gtx) && !menu.Items[index].Disabled && menu.Items[index].Label != "" {
			menu.chosen = index
			menu.picked = true
			menu.open = false
			return
		}
	}

	for {
		ev, ok := gtx.Event(
			pointer.Filter{Target: menu, Kinds: pointer.Press | pointer.Move | pointer.Enter},
			key.FocusFilter{Target: menu},
			key.Filter{Focus: menu, Name: key.NameEscape},
			key.Filter{Focus: menu, Name: key.NameUpArrow},
			key.Filter{Focus: menu, Name: key.NameDownArrow},
			key.Filter{Focus: menu, Name: key.NameReturn},
			key.Filter{Focus: menu, Name: key.NameEnter},
		)

		if !ok {
			break
		}

		switch value := ev.(type) {
		case pointer.Event:
			if value.Kind == pointer.Press {
				menu.open = false
				return
			}

			if !menu.known {
				menu.origin = ui.pointer.Sub(value.Position).Round()
				menu.known = true
			}
		case key.Event:
			if value.State != key.Press {
				continue
			}

			switch value.Name {
			case key.NameUpArrow:
				menu.step(-1)
			case key.NameDownArrow:
				menu.step(1)
			case key.NameReturn, key.NameEnter:
				if menu.active >= 0 {
					menu.chosen, menu.picked, menu.open = menu.active, true, false
					return
				}
			default:
				menu.open = false
				return
			}
		}
	}

	if gtx.Focused(menu) {
		menu.focused = true
	} else if !menu.focused && menu.focusTries < 4 {
		gtx.Execute(key.FocusCmd{Tag: menu})
		menu.focusTries++
		gtx.Execute(op.InvalidateCmd{})
	}

	ui.drawMenu(gtx, menu, menu.appear.Animate(gtx, 1, menuGrow), true)
}

func (ui *Kit) drawMenu(gtx Context, menu *Menu, progress float32, live bool) {
	rec := op.Record(gtx.Ops)

	if live {
		area := clip.Rect{Min: image.Pt(-catcherReach, -catcherReach), Max: image.Pt(catcherReach, catcherReach)}.Push(gtx.Ops)
		event.Op(gtx.Ops, menu)
		area.Pop()
	}

	pos := ui.clampMenu(gtx, menu)
	pivot := f32.Point{}
	lift := float32(-gtx.Dp(6)) * (1 - progress)

	if pos.X < menu.pos.X {
		pivot.X = float32(menu.size.X)
	}

	if pos.Y < menu.pos.Y {
		pivot.Y = float32(menu.size.Y)
		lift = -lift
	}

	scale := menuScale + (1-menuScale)*progress
	off := op.Offset(pos).Push(gtx.Ops)
	grow := op.Affine(f32.Affine2D{}.Scale(pivot, f32.Pt(scale, scale)).Offset(f32.Pt(0, lift))).Push(gtx.Ops)
	opacity := paint.PushOpacity(gtx.Ops, min(progress*1.4, 1))
	menu.size = ui.menuCard(gtx, menu).Size
	opacity.Pop()
	grow.Pop()
	off.Pop()

	op.Defer(gtx.Ops, rec.Stop())
}

func (ui *Kit) menuCard(gtx Context, menu *Menu) Dimensions {
	th := ui.Th
	width := menu.Width

	if width == 0 {
		width = menuWidth
	}

	gtx.Constraints = layout.Constraints{Min: image.Pt(gtx.Dp(width), 0), Max: image.Pt(gtx.Dp(width), 1<<20)}

	if menu.MaxHeight > 0 {
		gtx.Constraints.Max.Y = gtx.Dp(menu.MaxHeight)
	}

	iconColumn := false

	for _, it := range menu.Items {
		iconColumn = iconColumn || it.Icon != nil
	}

	rec := op.Record(gtx.Ops)
	dims := layout.UniformInset(6).Layout(gtx, func(gtx Context) Dimensions {
		if menu.MaxHeight > 0 {
			return menu.list.Layout(gtx, len(menu.Items), func(gtx Context, index int) Dimensions {
				return ui.menuItem(gtx, &menu.clks[index], menu.Items[index], menu.active == index, iconColumn)
			})
		}

		children := make([]layout.FlexChild, len(menu.Items))

		for index := range menu.Items {
			children[index] = layout.Rigid(func(gtx Context) Dimensions {
				return ui.menuItem(gtx, &menu.clks[index], menu.Items[index], menu.active == index, iconColumn)
			})
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	call := rec.Stop()

	radius := gtx.Dp(th.RadiusLarge)
	bounds := image.Rectangle{Max: dims.Size}
	ui.SurfaceRect(gtx, bounds, radius, th.Popup, true)

	area := clip.Rect(bounds).Push(gtx.Ops)
	event.Op(gtx.Ops, &menu.card)
	area.Pop()

	call.Add(gtx.Ops)
	return dims
}

func (ui *Kit) menuItem(gtx Context, clk *widget.Clickable, it MenuItem, active, iconColumn bool) Dimensions {
	th := ui.Th

	if it.Label == "" {
		return layout.Inset{Top: 4, Bottom: 4, Left: 6, Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
			return ui.Divider(gtx, false)
		})
	}

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		height := gtx.Dp(menuItemH)
		gtx.Constraints.Min.Y = height
		fg := th.Text

		if it.Danger {
			fg = th.Danger
		}

		if it.Disabled {
			fg = th.TextFaint
		}

		hv := ui.Hover(gtx, Key(clk, keyHover), (clk.Hovered() || active) && !it.Disabled)
		bg := Fade(th.Selection, hv)

		if hv > 0 && !it.Disabled && !it.Danger {
			fg = Lerp(fg, th.Text, hv)
		}

		dims := Background(gtx, bg, th.RadiusSmall, func(gtx Context) Dimensions {
			gtx.Constraints.Min.Y = height
			return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions {
						if it.Depth == 0 {
							return Dimensions{}
						}

						return layout.Inset{Left: menuIndent * unit.Dp(it.Depth-1), Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
							return icons.Nested.Layout(gtx, 14, th.TextFaint)
						})
					}),
					layout.Rigid(func(gtx Context) Dimensions {
						if !iconColumn {
							return Dimensions{}
						}

						col := image.Pt(gtx.Dp(24), 0)

						if it.Icon != nil {
							col.Y = it.Icon.Layout(gtx, 16, fg).Size.Y
						}

						return Dimensions{Size: col}
					}),
					layout.Flexed(1, func(gtx Context) Dimensions {
						gtx.Constraints.Min.Y = height
						return layout.W.Layout(gtx, func(gtx Context) Dimensions {
							style := TextStyle{Color: fg}

							if it.Checked {
								style.Weight = font.Medium
							}

							return ui.Label(gtx, style, it.Label)
						})
					}),
					layout.Rigid(func(gtx Context) Dimensions {
						if it.Checked {
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx Context) Dimensions {
								return icons.Check.Layout(gtx, 16, th.Accent)
							})
						}

						if it.Shortcut == "" {
							return Dimensions{}
						}

						return ui.Kbd(gtx, it.Shortcut)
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

func (ui *Kit) shadow(gtx Context, size image.Point, radius int) {
	base := color.NRGBA{A: 0x1c}

	if !ui.Th.Dark {
		base = color.NRGBA{A: 0x0a}
	}

	for index := 1; index <= 3; index++ {
		distance := gtx.Dp(unit.Dp(index * 3))
		area := image.Rect(distance/3, distance/2, size.X-distance/3, size.Y+distance)
		RRect(gtx, area, radius+distance/2, base)
	}
}

func (menu *Menu) step(dir int) {
	count := len(menu.Items)

	if count == 0 {
		return
	}

	active := menu.active

	if active < 0 && dir < 0 {
		active = count
	}

	for range count {
		active = (active + dir + count) % count

		if it := menu.Items[active]; it.Label != "" && !it.Disabled {
			menu.active = active

			if position := menu.list.Position; active < position.First || active >= position.First+position.Count-1 {
				menu.list.ScrollTo(active)
			}

			return
		}
	}
}

func (ui *Kit) clampMenu(gtx Context, menu *Menu) image.Point {
	pos := menu.pos

	if !menu.known || menu.size == (image.Point{}) {
		return pos
	}

	margin := gtx.Dp(8)
	point := menu.origin.Add(pos)

	if over := point.X + menu.size.X - (ui.window.X - margin); over > 0 {
		pos.X -= over
	}

	if gap := menu.origin.X + pos.X; gap < margin {
		pos.X += margin - gap
	}

	if point.Y+menu.size.Y > ui.window.Y-margin {
		pos.Y = max(pos.Y-menu.size.Y-gtx.Dp(36), margin-menu.origin.Y)
	}

	return pos
}
