package palette

import (
	"image"
	"image/color"
	"sort"
	"strings"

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

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
)

const (
	paletteWidth     = unit.Dp(640)
	paletteMaxRows   = 12
	paletteHint      = "Search, or type user@host to connect"
	rowHeight        = unit.Dp(30)
	spotlightRow     = unit.Dp(36)
	spotlightSearch  = unit.Dp(54)
	spotlightPadX    = unit.Dp(18)
	spotlightFooter  = unit.Dp(38)
	spotlightHintGap = unit.Dp(18)
	selectedRowLift  = 0.09
)

type Entry struct {
	Section string
	Title   string
	Detail  string
	Icon    *icons.Icon
	Run     func()
	Score   int
}

type Palette struct {
	Area    image.Rectangle
	ui      *kit.Kit
	entries func() []Entry
	quick   func(query string) (Entry, bool)
	onClose func()
	open    bool
	focus   bool
	editor  widget.Editor
	sel     int
	results []Entry
	query   string
	rows    []widget.Clickable
	list    layout.List
	scrim   bool
	hover   int
	appear  kit.Anim
}

func (palette *Palette) Show() {
	palette.open = true
	palette.focus = true
	palette.editor.SingleLine = true
	palette.editor.Submit = true
	palette.editor.SetText("")
	palette.query = "\x00"
	palette.sel = 0
	palette.hover = -1
}

func (palette *Palette) Close() {
	palette.open = false
}

func (palette *Palette) search(query string) {
	palette.list.Position = layout.Position{}
	all := palette.entries()
	palette.results = palette.results[:0]

	if entry, ok := palette.quick(query); ok {
		palette.results = append(palette.results, entry)
	}

	for _, entry := range all {
		size := max(fuzzy(entry.Title, query), fuzzy(entry.Detail, query)/2)

		if size <= 0 {
			continue
		}

		entry.Score = size
		palette.results = append(palette.results, entry)
	}

	order := map[string]int{"Quick connect": 0, "Hosts": 1, "Snippets": 2, "Actions": 3}
	sort.SliceStable(palette.results, func(index, next int) bool {
		first, second := palette.results[index], palette.results[next]

		if query == "" || order[first.Section] != order[second.Section] {
			return order[first.Section] < order[second.Section]
		}

		return first.Score > second.Score
	})

	if len(palette.results) > 60 {
		palette.results = palette.results[:60]
	}

	palette.sel = 0
}

func (palette *Palette) runSelected() {
	if palette.sel < 0 || palette.sel >= len(palette.results) {
		return
	}

	run := palette.results[palette.sel].Run
	palette.open = false
	run()
}

func (palette *Palette) Layout(gtx Context) {
	ui := palette.ui
	th := ui.Th
	if !palette.open {
		if palette.appear.Leave(gtx, 0, kit.Normal) <= 0 {
			return
		}

		gtx = gtx.Disabled()
	}

	ap := palette.appear.Animate(gtx, kit.B2F(palette.open), kit.Slow)

	if text := palette.editor.Text(); text != palette.query {
		palette.query = text
		palette.search(text)
	}

	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &palette.editor, Name: key.NameEscape},
			key.Filter{Focus: &palette.editor, Name: key.NameUpArrow},
			key.Filter{Focus: &palette.editor, Name: key.NameDownArrow},
			pointer.Filter{Target: &palette.scrim, Kinds: pointer.Press},
		)

		if !ok {
			break
		}

		switch value := ev.(type) {
		case pointer.Event:
			palette.open = false
			palette.onClose()
			return
		case key.Event:
			if value.State != key.Press {
				continue
			}

			switch value.Name {
			case key.NameEscape:
				palette.open = false
				palette.onClose()
				return
			case key.NameUpArrow:
				palette.sel = max(palette.sel-1, 0)
				palette.reveal()
			case key.NameDownArrow:
				palette.sel = min(palette.sel+1, len(palette.results)-1)
				palette.reveal()
			}
		}
	}

	for {
		ev, ok := palette.editor.Update(gtx)

		if !ok {
			break
		}

		if _, ok := ev.(widget.SubmitEvent); ok {
			palette.runSelected()
			palette.onClose()
			return
		}
	}

	if len(palette.rows) < len(palette.results) {
		palette.rows = make([]widget.Clickable, len(palette.results)+16)
	}

	for index := range palette.results {
		if palette.rows[index].Clicked(gtx) {
			palette.sel = index
			palette.runSelected()
			return
		}
	}

	if palette.focus {
		gtx.Execute(key.FocusCmd{Tag: &palette.editor})
		palette.focus = false
	}

	size := gtx.Constraints.Max
	kit.Rect(gtx, image.Rectangle{Max: size}, kit.Fade(th.Scrim, ap*0.8))
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &palette.scrim)
	area.Pop()

	box := palette.Area

	if box.Empty() {
		box = image.Rectangle{Max: size}
	}

	width := min(gtx.Dp(paletteWidth), box.Dx()-gtx.Dp(32))
	x := box.Min.X + (box.Dx()-width)/2
	y := box.Min.Y + box.Dy()/6 - int(float32(gtx.Dp(8))*(1-ap))
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, ap).Pop()

	gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, size.Y-y-gtx.Dp(40))}

	spotlight := th.Chrome.Spotlight
	rec := op.Record(gtx.Ops)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			if spotlight {
				return palette.spotlightSearch(gtx)
			}

			return layout.UniformInset(10).Layout(gtx, func(gtx Context) Dimensions {
				return ui.Field(gtx, &palette.editor, kit.FieldOpts{Hint: paletteHint, Icon: icons.Search})
			})
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if len(palette.results) == 0 {
				return layout.UniformInset(16).Layout(gtx, func(gtx Context) Dimensions { return ui.Muted(gtx, "No results") })
			}

			rowH := gtx.Dp(palette.rowHeight())
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, rowH*paletteMaxRows+gtx.Dp(40))
			palette.list.Axis = layout.Vertical
			return layout.Inset{Top: 4, Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
				return palette.list.Layout(gtx, len(palette.results), func(gtx Context, index int) Dimensions {
					return palette.row(gtx, index)
				})
			})
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if !spotlight {
				return Dimensions{}
			}

			return palette.spotlightFooter(gtx)
		}),
	)
	call := rec.Stop()

	bounds := image.Rectangle{Max: dims.Size}
	radius := gtx.Dp(th.RadiusLarge)
	kit.RRect(gtx, bounds.Add(image.Pt(0, gtx.Dp(6))), radius, theme.WithAlpha(th.Scrim, 0x50))
	kit.RRect(gtx, bounds, radius, th.Popup)
	kit.Border(gtx, bounds, radius, 1, th.Divider)
	cardArea := clip.Rect(bounds).Push(gtx.Ops)
	event.Op(gtx.Ops, &palette.list)
	cardArea.Pop()
	call.Add(gtx.Ops)
}

func (palette *Palette) row(gtx Context, index int) Dimensions {
	ui := palette.ui
	th := ui.Th
	entry := palette.results[index]

	header := index == 0 || palette.results[index-1].Section != entry.Section

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			if !header {
				return Dimensions{}
			}

			return layout.Inset{Left: 16, Top: 8, Bottom: 4}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.SectionTitle(gtx, entry.Section)
			})
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if hv := palette.rows[index].Hovered(); hv && palette.hover != index {
				palette.hover, palette.sel = index, index
			} else if !hv && palette.hover == index {
				palette.hover = -1
			}

			return palette.rows[index].Layout(gtx, func(gtx Context) Dimensions {
				height := gtx.Dp(palette.rowHeight())
				size := image.Pt(gtx.Constraints.Max.X, height)

				if index == palette.sel {
					kit.RRect(gtx, image.Rect(gtx.Dp(6), 0, size.X-gtx.Dp(6), height), gtx.Dp(th.RadiusSmall), kit.Lerp(th.Popup, th.Text, selectedRowLift))
				}

				gtx.Constraints = layout.Exact(size)
				layout.Inset{Left: 16, Right: 16}.Layout(gtx, func(gtx Context) Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions { return entry.Icon.Layout(gtx, 16, th.TextMuted) }),
						layout.Rigid(kit.Gap(10)),
						layout.Rigid(func(gtx Context) Dimensions {
							gtx.Constraints.Max.X = gtx.Constraints.Max.X * 6 / 10
							return ui.Text(gtx, entry.Title)
						}),
						layout.Rigid(kit.Gap(10)),
						layout.Flexed(1, func(gtx Context) Dimensions {
							if entry.Section == "Actions" {
								return Dimensions{Size: gtx.Constraints.Min}
							}

							return ui.Label(gtx, kit.TextStyle{Color: th.TextFaint, Size: th.TextSizeSmall, Mono: entry.Section == "Snippets"}, entry.Detail)
						}),
						layout.Rigid(func(gtx Context) Dimensions {
							if entry.Section != "Actions" || entry.Detail == "" {
								return Dimensions{}
							}

							if th.Chrome.Spotlight {
								return ui.Shortcut(gtx, entry.Detail)
							}

							return ui.Label(gtx, kit.TextStyle{Color: th.TextFaint, Size: th.TextSizeSmall}, entry.Detail)
						}),
					)
				})
				kit.Cursor(gtx, size, pointer.CursorPointer)
				return Dimensions{Size: size}
			})
		}),
	)
}

func (palette *Palette) rowHeight() unit.Dp {
	if palette.ui.Th.Chrome.Spotlight {
		return spotlightRow
	}

	return rowHeight
}

func (palette *Palette) spotlightSearch(gtx Context) Dimensions {
	ui := palette.ui
	th := ui.Th
	height := gtx.Dp(spotlightSearch)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, height)
			gtx.Constraints.Max.Y = height

			return layout.Inset{Left: spotlightPadX, Right: spotlightPadX}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions { return icons.Search.Layout(gtx, 18, th.TextMuted) }),
					layout.Rigid(kit.Gap(12)),
					layout.Flexed(1, func(gtx Context) Dimensions {
						gtx.Constraints.Min.Y = height
						return layout.W.Layout(gtx, func(gtx Context) Dimensions {
							gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
							editor := material.Editor(ui.Mat, &palette.editor, paletteHint)
							editor.Font = ui.Font(font.Normal)
							editor.TextSize = th.TextSizeLarge
							editor.Color = th.Text
							editor.HintColor = th.TextFaint
							editor.SelectionColor = theme.WithAlpha(th.Text, 0x30)
							return editor.Layout(gtx)
						})
					}),
				)
			})
		}),
		layout.Rigid(func(gtx Context) Dimensions { return divider(gtx, th.Divider) }),
	)
}

func (palette *Palette) spotlightFooter(gtx Context) Dimensions {
	ui := palette.ui
	th := ui.Th
	hint := func(label string, keys ...string) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Right: spotlightHintGap}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions { return ui.Keycaps(gtx, keys...) }),
					layout.Rigid(kit.Gap(8)),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, label)
					}),
				)
			})
		})
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions { return divider(gtx, th.Divider) }),
		layout.Rigid(func(gtx Context) Dimensions {
			height := gtx.Dp(spotlightFooter)
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, height)
			gtx.Constraints.Max.Y = height

			return layout.Inset{Left: spotlightPadX, Right: spotlightPadX}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					hint("Navigate", "↑", "↓"),
					hint("Open", "↵"),
					hint("Close", "Esc"),
				)
			})
		}),
	)
}

func divider(gtx Context, tint color.NRGBA) Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(1), 1))
	kit.Rect(gtx, image.Rectangle{Max: size}, tint)
	return Dimensions{Size: size}
}

func (palette *Palette) reveal() {
	pos := palette.list.Position

	if palette.sel < pos.First || palette.sel == pos.First && pos.Offset > 0 {
		palette.list.ScrollTo(palette.sel)
		return
	}

	last := pos.First + pos.Count - 1

	if pos.OffsetLast < 0 {
		last--
	}

	if palette.sel > last {
		palette.list.ScrollBy(float32(palette.sel - last))
	}
}

func fuzzy(text, query string) int {
	text, query = strings.ToLower(text), strings.ToLower(query)

	if query == "" {
		return 1
	}

	if strings.HasPrefix(text, query) {
		return 1000 - len(text)
	}

	if index := strings.Index(text, query); index >= 0 {
		return 500 - index
	}

	score, si := 100, 0

	for _, letter := range query {
		next := strings.IndexRune(text[si:], letter)

		if next < 0 {
			return 0
		}

		score -= next
		si += next + len(string(letter))
	}

	return max(score, 1)
}

func New(ui *kit.Kit, entries func() []Entry, quick func(query string) (Entry, bool), onClose func()) *Palette {
	return &Palette{ui: ui, entries: entries, quick: quick, onClose: onClose}
}

func (palette *Palette) IsOpen() bool {
	return palette.open
}

func (palette *Palette) Selected() int {
	return palette.sel
}

func (palette *Palette) Scroll() layout.Position {
	return palette.list.Position
}

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

func (palette *Palette) SetQuery(query string) {
	palette.editor.SetText(query)
}
