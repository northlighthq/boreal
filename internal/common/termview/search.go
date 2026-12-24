package termview

import (
	"fmt"
	"image"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/northlighthq/vt"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
)

const (
	searchWidth   = unit.Dp(380)
	searchRefresh = 250 * time.Millisecond
)

type search struct {
	open      bool
	focus     bool
	editor    widget.Editor
	matchCase widget.Bool
	prev      widget.Clickable
	next      widget.Clickable
	close     widget.Clickable

	query    string
	caseSens bool
	matches  []vt.Match
	current  int
	gen      uint64
	lastScan time.Time
}

func (search *search) show() {
	search.open = true
	search.focus = true
	search.editor.SingleLine = true
	search.editor.Submit = true
	search.editor.SetCaret(search.editor.Len(), 0)
}

func (search *search) refresh(view *View) {
	if !search.open {
		return
	}

	text := search.editor.Text()
	gen := view.backend.Terminal().Generation()
	changed := text != search.query || search.matchCase.Value != search.caseSens

	if !changed && (gen == search.gen || time.Since(search.lastScan) < searchRefresh) {
		return
	}

	search.query, search.caseSens, search.gen, search.lastScan = text, search.matchCase.Value, gen, time.Now()
	search.matches = view.backend.Terminal().Find(text, search.caseSens)

	if changed {
		search.current = len(search.matches) - 1
		view.revealMatch()
	}

	search.current = min(search.current, len(search.matches)-1)
}

func (view *View) stepMatch(dir int) {
	search := &view.search
	count := len(search.matches)

	if count == 0 {
		return
	}

	search.current = ((search.current+dir)%count + count) % count
	view.revealMatch()
}

func (view *View) revealMatch() {
	search := &view.search

	if search.current < 0 || search.current >= len(search.matches) {
		return
	}

	frame := &view.frame
	base := frame.TopLine + frame.Offset
	line := search.matches[search.current].Start.Line

	if line >= frame.TopLine && line < frame.TopLine+frame.Rows {
		return
	}

	view.offset = min(max(base-line+frame.Rows/2, 0), frame.Scrollback)
}

func (view *View) layoutSearchBar(gtx layout.Context, size image.Point) {
	ui := view.kit
	th := ui.Th
	search := &view.search

	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &search.editor, Name: key.NameEscape},
			key.Filter{Focus: &search.editor, Name: key.NameReturn, Required: key.ModShift},
			key.Filter{Focus: &search.editor, Name: key.NameUpArrow},
			key.Filter{Focus: &search.editor, Name: key.NameDownArrow},
		)

		if !ok {
			break
		}

		keyEvent, ok := ev.(key.Event)

		if !ok || keyEvent.State != key.Press {
			continue
		}

		switch keyEvent.Name {
		case key.NameEscape:
			search.open = false
			view.wantFocus = true
			return
		case key.NameReturn, key.NameDownArrow:
			view.stepMatch(1)
		case key.NameUpArrow:
			view.stepMatch(-1)
		}
	}

	for {
		ev, ok := search.editor.Update(gtx)

		if !ok {
			break
		}

		if _, ok := ev.(widget.SubmitEvent); ok {
			view.stepMatch(-1)
		}
	}

	if search.prev.Clicked(gtx) {
		view.stepMatch(-1)
	}

	if search.next.Clicked(gtx) {
		view.stepMatch(1)
	}

	if search.close.Clicked(gtx) {
		search.open = false
		view.wantFocus = true
		return
	}

	if search.focus {
		gtx.Execute(key.FocusCmd{Tag: &search.editor})
		search.focus = false
	}

	width := min(gtx.Dp(searchWidth), size.X-gtx.Dp(16))
	x := size.X - width - gtx.Dp(16)
	defer op.Offset(image.Pt(x, gtx.Dp(8))).Push(gtx.Ops).Pop()

	gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Dp(44))}

	rec := op.Record(gtx.Ops)
	dims := layout.UniformInset(5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return ui.Field(gtx, &search.editor, kit.FieldOpts{
					Hint:    "Search",
					Icon:    icons.Search,
					Invalid: search.query != "" && len(search.matches) == 0,
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					label := "0 results"

					if count := len(search.matches); count > 0 {
						label = fmt.Sprintf("%d/%d", search.current+1, count)
					}

					return ui.Small(gtx, label)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.IconButton(gtx, &search.prev, icons.ExpandLess, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.IconButton(gtx, &search.next, icons.ExpandMore, false)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return search.matchCase.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					fg := th.TextMuted
					var bg = th.Panel
					bg.A = 0

					if search.matchCase.Value {
						fg, bg = th.Accent, th.AccentSoft
					}

					return kit.Background(gtx, bg, th.RadiusSmall, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 6, Right: 6, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return ui.Label(gtx, kit.TextStyle{Color: fg, Size: th.TextSizeSmall}, "Aa")
						})
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.IconButton(gtx, &search.close, icons.Close, false)
			}),
		)
	})
	call := rec.Stop()

	area := image.Rectangle{Max: dims.Size}
	kit.RRect(gtx, area, gtx.Dp(th.Radius), th.Popup)
	kit.Border(gtx, area, gtx.Dp(th.Radius), 1, th.Divider)
	call.Add(gtx.Ops)
}
