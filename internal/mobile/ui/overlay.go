package ui

import (
	"image"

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

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
)

const overlayGap = unit.Dp(24)

type SheetItem struct {
	Icon   *icons.Icon
	Label  string
	Value  string
	Danger bool
	Do     func()
}

type Sheet struct {
	Title    string
	Subtitle string
	Items    []SheetItem
	clks     []widget.Clickable
	list     layout.List
	appear   kit.Anim
	closing  bool
	chosen   func()
	grabbed  bool
}

func holdKeys(gtx Context, tag event.Tag, grabbed *bool) {
	for {
		if _, ok := gtx.Event(key.FocusFilter{Target: tag}, key.Filter{Focus: tag, Name: ""}); !ok {
			break
		}
	}

	if !*grabbed {
		*grabbed = true
		gtx.Execute(key.FocusCmd{Tag: tag})
	}
}

func (sheet *Sheet) Dismiss() {
	sheet.closing = true
}

func (sheet *Sheet) Layout(gtx Context, ui *kit.Kit) bool {
	th := ui.Th

	if len(sheet.clks) != len(sheet.Items) {
		sheet.clks = make([]widget.Clickable, len(sheet.Items))
	}

	holdKeys(gtx, sheet, &sheet.grabbed)

	for index := range sheet.clks {
		if sheet.clks[index].Clicked(gtx) && !sheet.closing {
			sheet.chosen = sheet.Items[index].Do
			sheet.closing = true
		}
	}

	target := float32(1)

	if sheet.closing {
		target = 0
	}

	progress := sheet.appear.Animate(gtx, target, kit.Normal)

	if sheet.closing && progress == 0 {
		if sheet.chosen != nil {
			sheet.chosen()
		}

		return true
	}

	size := gtx.Constraints.Max
	scrim(gtx, ui, size, progress, func() { sheet.closing = true })

	rec := op.Record(gtx.Ops)
	nested := gtx
	nested.Constraints = layout.Constraints{Min: image.Pt(size.X, 0), Max: image.Pt(size.X, size.Y-gtx.Dp(overlayGap))}
	dims := layout.Inset{Top: 10, Bottom: 18}.Layout(nested, func(gtx Context) Dimensions {
		children := []Widget{
			func(gtx Context) Dimensions {
				return layout.N.Layout(gtx, func(gtx Context) Dimensions {
					area := image.Rect(0, 0, gtx.Dp(36), gtx.Dp(4))
					kit.RRect(gtx, area, area.Max.Y/2, th.Border)
					return Dimensions{Size: area.Max}
				})
			},
		}

		if sheet.Title != "" {
			children = append(children, func(gtx Context) Dimensions {
				return layout.Inset{Left: 24, Right: 24, Top: 18, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.Label(gtx, kit.TextStyle{Size: TextBody + 1, Weight: font.SemiBold, MaxLines: 1}, sheet.Title)
						}),
						layout.Rigid(func(gtx Context) Dimensions {
							if sheet.Subtitle == "" {
								return Dimensions{}
							}

							return layout.Inset{Top: 2}.Layout(gtx, func(gtx Context) Dimensions {
								return ui.Label(gtx, kit.TextStyle{Size: TextSub, Color: th.TextMuted, MaxLines: 1}, sheet.Subtitle)
							})
						}),
					)
				})
			})
		}

		for index, it := range sheet.Items {
			children = append(children, func(gtx Context) Dimensions {
				fg := th.Text

				if it.Danger {
					fg = th.Danger
				}

				return Row(gtx, ui, &sheet.clks[index], RowOpts{
					Title:  it.Label,
					Value:  it.Value,
					Danger: it.Danger,
					Lead: func(gtx Context) Dimensions {
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx Context) Dimensions { return it.Icon.Layout(gtx, 22, fg) })
					},
				})
			})
		}

		return scroll(gtx, &sheet.list, children)
	})
	call := rec.Stop()

	y := size.Y - int(float32(dims.Size.Y)*easeOut(progress))
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	radius := gtx.Dp(22)
	area := image.Rectangle{Max: image.Pt(size.X, dims.Size.Y+radius)}
	paint.FillShape(gtx.Ops, th.Popup, clip.RRect{Rect: area, NE: radius, NW: radius}.Op(gtx.Ops))
	block(gtx, sheet, area.Max)
	call.Add(gtx.Ops)
	return false
}

type Dialog struct {
	Title    string
	Message  string
	Detail   string
	Field    *widget.Editor
	Hint     string
	Confirm  string
	Cancel   string
	Danger   bool
	Reply    func(ok bool, text string)
	ok       widget.Clickable
	no       widget.Clickable
	list     layout.List
	appear   kit.Anim
	closing  bool
	answered bool
	result   bool
	focused  bool
}

func (dialog *Dialog) Dismiss() {
	dialog.closing = true
}

func (dialog *Dialog) Layout(gtx Context, ui *kit.Kit) bool {
	th := ui.Th

	if dialog.ok.Clicked(gtx) {
		dialog.result, dialog.closing = true, true
	}

	if dialog.no.Clicked(gtx) {
		dialog.closing = true
	}

	if dialog.Field != nil && !dialog.focused {
		dialog.focused = true
		gtx.Execute(key.FocusCmd{Tag: dialog.Field})
	}

	if dialog.Field != nil {
		for {
			ev, ok := dialog.Field.Update(gtx)

			if !ok {
				break
			}

			if _, ok := ev.(widget.SubmitEvent); ok {
				dialog.result, dialog.closing = true, true
			}
		}
	}

	target := float32(1)

	if dialog.closing {
		target = 0
	}

	progress := dialog.appear.Animate(gtx, target, kit.Normal)

	if dialog.closing && !dialog.answered {
		dialog.answered = true
		text := ""

		if dialog.Field != nil {
			text = dialog.Field.Text()
		}

		if dialog.Reply != nil {
			dialog.Reply(dialog.result, text)
		}
	}

	if dialog.closing && progress == 0 {
		return true
	}

	size := gtx.Constraints.Max
	scrim(gtx, ui, size, progress, nil)
	defer paint.PushOpacity(gtx.Ops, progress).Pop()

	width := min(size.X-gtx.Dp(48), gtx.Dp(400))
	rec := op.Record(gtx.Ops)
	nested := gtx
	nested.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, size.Y-gtx.Dp(overlayGap))}
	dims := layout.UniformInset(24).Layout(nested, func(gtx Context) Dimensions {
		children := []Widget{
			func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: TextBar, Weight: font.SemiBold, MaxLines: 2}, dialog.Title)
			},
		}

		if dialog.Message != "" {
			children = append(children, func(gtx Context) Dimensions {
				return layout.Inset{Top: 10}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: TextSub, Color: th.TextMuted, MaxLines: 8}, dialog.Message)
				})
			})
		}

		if dialog.Detail != "" {
			children = append(children, func(gtx Context) Dimensions {
				return layout.Inset{Top: 14}.Layout(gtx, func(gtx Context) Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					rec := op.Record(gtx.Ops)
					dims := layout.UniformInset(12).Layout(gtx, func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Size: TextCaption, Mono: true, MaxLines: 4}, dialog.Detail)
					})
					call := rec.Stop()
					kit.RRect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(10), th.Field)
					call.Add(gtx.Ops)
					return dims
				})
			})
		}

		if dialog.Field != nil {
			children = append(children, func(gtx Context) Dimensions {
				return layout.Inset{Top: 16}.Layout(gtx, func(gtx Context) Dimensions {
					return Field(gtx, ui, dialog.Field, FieldOpts{Hint: dialog.Hint})
				})
			})
		}

		children = append(children,
			Gap(22),
			func(gtx Context) Dimensions {
				kind := Primary

				if dialog.Danger {
					kind = Destructive
				}

				return Button(gtx, ui, &dialog.ok, kind, nil, dialog.Confirm, true)
			},
		)

		if dialog.Cancel != "" {
			children = append(children,
				Gap(10),
				func(gtx Context) Dimensions { return Button(gtx, ui, &dialog.no, Secondary, nil, dialog.Cancel, true) },
			)
		}

		return scroll(gtx, &dialog.list, children)
	})
	call := rec.Stop()

	off := image.Pt((size.X-dims.Size.X)/2, (size.Y-dims.Size.Y)/2+int((1-easeOut(progress))*float32(gtx.Dp(16))))
	defer op.Offset(off).Push(gtx.Ops).Pop()
	ui.SurfaceRect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(22), th.Popup, true)
	block(gtx, dialog, dims.Size)
	call.Add(gtx.Ops)
	return false
}

func scrim(gtx Context, ui *kit.Kit, size image.Point, progress float32, tap func()) {
	tag := &ui.Th

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Release})

		if !ok {
			break
		}

		if pointerEvent, ok := ev.(pointer.Event); ok && pointerEvent.Kind == pointer.Release && tap != nil {
			tap()
		}
	}

	area := image.Rectangle{Max: size}
	kit.Rect(gtx, area, kit.Fade(ui.Th.Scrim, progress))
	defer clip.Rect(area).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
}

func block(gtx Context, tag event.Tag, size image.Point) {
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Release}); !ok {
			break
		}
	}

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
}

func easeOut(progress float32) float32 {
	return 1 - (1-progress)*(1-progress)*(1-progress)
}

func scroll(gtx Context, list *layout.List, children []Widget) Dimensions {
	list.Axis = layout.Vertical
	return list.Layout(gtx, len(children), func(gtx Context, index int) Dimensions { return children[index](gtx) })
}
