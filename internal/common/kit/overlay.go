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

type Select struct {
	Value int
	btn   widget.Clickable
	menu  Menu
}

func (choices *Select) Update(gtx Context) bool {
	if index, ok := choices.menu.Chosen(); ok && index != choices.Value {
		choices.Value = index
		return true
	}

	return false
}

type Option struct {
	Label string
	Icon  *icons.Icon
}

func (ui *Kit) Select(gtx Context, choices *Select, options []string) Dimensions {
	opts := make([]Option, len(options))

	for index, option := range options {
		opts[index].Label = option
	}

	return ui.SelectOptions(gtx, choices, opts)
}

func (ui *Kit) SelectOptions(gtx Context, open *Select, options []Option) Dimensions {
	th := ui.Th
	open.Update(gtx)

	if open.btn.Clicked(gtx) {
		items := make([]MenuItem, len(options))

		for index, option := range options {
			items[index] = MenuItem{Label: option.Label, Icon: option.Icon, Checked: index == open.Value}
		}

		open.menu.Open(items, image.Pt(0, gtx.Dp(th.FieldHeight)+gtx.Dp(2)))
	}

	var current Option

	if open.Value >= 0 && open.Value < len(options) {
		current = options[open.Value]
	}

	dims := open.btn.Layout(gtx, func(gtx Context) Dimensions {
		height := gtx.Dp(th.FieldHeight)
		width := gtx.Constraints.Max.X

		if gtx.Constraints.Min.X > 0 {
			width = gtx.Constraints.Min.X
		}

		size := image.Pt(width, height)
		area := image.Rectangle{Max: size}
		RRect(gtx, area, gtx.Dp(th.RadiusSmall), th.Field)

		line := th.FieldLine

		if open.menu.IsOpen() {
			line = th.TextFaint
		}

		Border(gtx, area, gtx.Dp(th.RadiusSmall), 1, line)

		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 8, Right: 4}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					if current.Icon == nil {
						return Dimensions{}
					}

					return layout.Inset{Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
						return current.Icon.Layout(gtx, 16, th.TextMuted)
					})
				}),
				layout.Flexed(1, func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = height
					return layout.W.Layout(gtx, func(gtx Context) Dimensions {
						return ui.Label(gtx, TextStyle{}, current.Label)
					})
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					return icons.ExpandMore.Layout(gtx, 18, th.TextMuted)
				}),
			)
		})
		Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})

	open.menu.Width = unit.Dp(float32(dims.Size.X) / gtx.Metric.PxPerDp)
	ui.Menu(gtx, &open.menu)
	return dims
}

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
