package dialogs

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const LabelWidth = unit.Dp(110)

func SingleLine(eds ...*widget.Editor) {
	for _, editor := range eds {
		editor.SingleLine = true
		editor.Submit = true
	}
}

type Confirm struct {
	ui                     *kit.Kit
	title, message, action string
	onOK                   func()
	dlg                    kit.Dialog
	ok, cancel             widget.Clickable
}

func NewConfirm(ui *kit.Kit, title, message, action string, onOK func()) *Confirm {
	return &Confirm{ui: ui, title: title, message: message, action: action, onOK: onOK}
}

func (confirm *Confirm) Layout(gtx Context) bool {
	ui := confirm.ui

	if confirm.ok.Clicked(gtx) {
		confirm.onOK()
		return true
	}

	if confirm.cancel.Clicked(gtx) {
		return true
	}

	return ui.Dialog(gtx, &confirm.dlg, kit.DialogOpts{
		Title: confirm.title,
		Width: 420,
		Body: func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Color: ui.Th.TextMuted, MaxLines: 6}, confirm.message)
		},
		Footer: kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &confirm.cancel, kit.Ghost, nil, "Cancel") },
			func(gtx Context) Dimensions { return ui.Button(gtx, &confirm.ok, kit.Danger, nil, confirm.action) },
		),
	})
}

type Field struct {
	Label    string
	Hint     string
	Mono     bool
	Multi    bool
	Secret   bool
	Generate func() string
	Editor   widget.Editor
	reveal   widget.Clickable
	generate widget.Clickable
	shown    bool
}

func NewField(label, hint, value string) *Field {
	field := &Field{Label: label, Hint: hint}
	field.Editor.SetText(value)
	return field
}

type Form struct {
	ui       *kit.Kit
	title    string
	Subtitle string
	action   string
	Width    unit.Dp
	fields   []*Field
	Extra    func(gtx Context) Dimensions
	OnOK     func(values []string) bool
	dlg      kit.Dialog
	ok       widget.Clickable
	cancel   widget.Clickable
	focused  bool
}

func NewForm(ui *kit.Kit, title, action string, fields ...*Field) *Form {
	for _, field := range fields {
		field.Editor.SingleLine = !field.Multi
		field.Editor.Submit = !field.Multi

		if field.Secret {
			field.Editor.Mask = '•'
		}
	}

	return &Form{ui: ui, title: title, action: action, fields: fields, Width: 480}
}

func (form *Form) Dialog() *kit.Dialog {
	return &form.dlg
}

func (form *Form) Values() []string {
	out := make([]string, len(form.fields))

	for index, field := range form.fields {
		out[index] = field.Editor.Text()
	}

	return out
}

func (form *Form) Layout(gtx Context) bool {
	ui := form.ui

	submit := form.ok.Clicked(gtx)

	for _, field := range form.fields {
		if field.Generate != nil && field.generate.Clicked(gtx) {
			field.Editor.SetText(field.Generate())
			field.shown = true
			field.Editor.Mask = 0
		}

		if field.reveal.Clicked(gtx) {
			field.shown = !field.shown
			field.Editor.Mask = '•'

			if field.shown {
				field.Editor.Mask = 0
			}
		}
	}

	for _, field := range form.fields {
		for {
			ev, ok := field.Editor.Update(gtx)

			if !ok {
				break
			}

			if _, ok := ev.(widget.SubmitEvent); ok {
				submit = true
			}
		}
	}

	if submit && form.OnOK(form.Values()) {
		return true
	}

	if form.cancel.Clicked(gtx) {
		return true
	}

	if !form.focused && len(form.fields) > 0 {
		gtx.Execute(key.FocusCmd{Tag: &form.fields[0].Editor})
		form.focused = true
	}

	return ui.Dialog(gtx, &form.dlg, kit.DialogOpts{
		Title:    form.title,
		Subtitle: form.Subtitle,
		Width:    form.Width,
		Body: func(gtx Context) Dimensions {
			var children []layout.FlexChild

			for _, field := range form.fields {
				children = append(children, layout.Rigid(func(gtx Context) Dimensions {
					return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx Context) Dimensions {
						if field.Multi {
							return form.multiField(gtx, field)
						}

						fieldOpts := kit.FieldOpts{Hint: field.Hint, Mono: field.Mono}

						if field.Secret {
							ic := icons.Visibility

							if field.shown {
								ic = icons.VisibilityOff
							}

							fieldOpts.Trailing = func(gtx Context) Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx Context) Dimensions {
										if field.Generate == nil {
											return Dimensions{}
										}

										return ui.IconButtonSized(gtx, &field.generate, icons.Refresh, false, 22, 16, ui.Th.TextMuted)
									}),
									layout.Rigid(func(gtx Context) Dimensions {
										return ui.IconButtonSized(gtx, &field.reveal, ic, false, 22, 16, ui.Th.TextMuted)
									}),
								)
							}
						}

						return ui.LabeledField(gtx, field.Label, &field.Editor, fieldOpts)
					})
				}))
			}

			if form.Extra != nil {
				children = append(children, layout.Rigid(form.Extra))
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		},
		Footer: kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &form.cancel, kit.Ghost, nil, "Cancel") },
			func(gtx Context) Dimensions { return ui.Button(gtx, &form.ok, kit.Primary, nil, form.action) },
		),
	})
}

func (form *Form) multiField(gtx Context, field *Field) Dimensions {
	ui := form.ui
	th := ui.Th

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, field.Label)
			})
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			height := gtx.Dp(110)
			size := image.Pt(gtx.Constraints.Max.X, height)
			area := image.Rectangle{Max: size}
			kit.RRect(gtx, area, gtx.Dp(th.Radius), th.Field)
			line := th.FieldLine

			if gtx.Focused(&field.Editor) {
				line = th.TextFaint
			}

			kit.Border(gtx, area, gtx.Dp(th.Radius), 1, line)
			ui.FieldArea(gtx, &field.Editor, size)

			gtx.Constraints = layout.Exact(size)
			layout.UniformInset(8).Layout(gtx, func(gtx Context) Dimensions {
				return layout.NW.Layout(gtx, func(gtx Context) Dimensions {
					gtx.Constraints.Min = gtx.Constraints.Max
					return ui.Editor(gtx, &field.Editor, field.Hint, true)
				})
			})
			return Dimensions{Size: size}
		}),
	)
}
