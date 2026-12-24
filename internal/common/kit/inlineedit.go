package kit

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
)

type InlineEdit struct {
	editor  widget.Editor
	focused bool
	had     bool
	cancel  widget.Clickable
	confirm widget.Clickable
	inside  bool
	seen    int
	blurred bool
}

type EditResult int

const (
	Editing EditResult = iota
	EditCommit
	EditCancel
)

func (edit *InlineEdit) Start(ui *Kit, text string) {
	*edit = InlineEdit{}
	edit.editor.SingleLine = true
	edit.editor.Submit = true
	edit.editor.SetText(text)
	edit.editor.SetCaret(len([]rune(text)), 0)
	edit.seen = ui.Presses()
}

func (edit *InlineEdit) Text() string { return edit.editor.Text() }

func (edit *InlineEdit) Blurred() bool { return edit.blurred }

func (edit *InlineEdit) Layout(gtx Context, ui *Kit, hint string) (Dimensions, EditResult) {
	th := ui.Th

	for {
		ev, ok := edit.editor.Update(gtx)

		if !ok {
			break
		}

		if _, ok := ev.(widget.SubmitEvent); ok {
			edit.blurred = false
			return Dimensions{}, EditCommit
		}
	}

	for {
		ev, ok := gtx.Event(key.Filter{Focus: &edit.editor, Name: key.NameEscape})

		if !ok {
			break
		}

		if ev, ok := ev.(key.Event); ok && ev.State == key.Press {
			return Dimensions{}, EditCancel
		}
	}

	if edit.cancel.Clicked(gtx) {
		return Dimensions{}, EditCancel
	}

	if edit.confirm.Clicked(gtx) {
		edit.blurred = false
		return Dimensions{}, EditCommit
	}

	if !edit.focused {
		gtx.Execute(key.FocusCmd{Tag: &edit.editor})
		edit.focused = true
	}

	if gtx.Focused(&edit.editor) {
		edit.had = true
	} else if edit.had && !edit.cancel.Pressed() && !edit.confirm.Pressed() {
		edit.blurred = true
		return Dimensions{}, EditCommit
	}

	height := gtx.Dp(inlineEditHeight)
	size := image.Pt(gtx.Constraints.Max.X, height)

	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &edit.inside, Kinds: pointer.Press}); !ok {
			break
		}

		edit.seen = ui.Presses()
	}

	if ui.Presses() != edit.seen {
		edit.blurred = true
		return Dimensions{}, EditCommit
	}

	pass := pointer.PassOp{}.Push(gtx.Ops)
	in := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &edit.inside)
	in.Pop()
	pass.Pop()
	ui.FieldArea(gtx, &edit.editor, size)

	gtx.Constraints = layout.Exact(size)
	area := image.Rectangle{Max: size}
	radius := gtx.Dp(th.RadiusSmall)
	halo := gtx.Dp(inlineEditHalo)
	Border(gtx, area.Inset(-halo), radius+halo, float32(halo), Fade(th.Accent, inlineEditHaloAlpha))
	RRect(gtx, area, radius, th.Field)
	Border(gtx, area, radius, 1, Fade(th.Accent, inlineEditLineAlpha))
	layout.Inset{Left: 8, Right: 2}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = height
				return layout.W.Layout(gtx, func(gtx Context) Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Top: inlineEditNudge}.Layout(gtx, func(gtx Context) Dimensions { return ui.Editor(gtx, &edit.editor, hint, false) })
				})
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.IconButtonSized(gtx, &edit.confirm, icons.Check, false, 22, 14, th.Accent)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.IconButtonSized(gtx, &edit.cancel, icons.Close, false, 22, 12, th.TextMuted)
			}),
		)
	})
	return Dimensions{Size: size}, Editing
}

func (edit *InlineEdit) Editor() *widget.Editor {
	return &edit.editor
}

const (
	inlineEditHeight    = 28
	inlineEditHalo      = 2
	inlineEditHaloAlpha = 0.08
	inlineEditLineAlpha = 0.4
	inlineEditNudge     = 2
)
