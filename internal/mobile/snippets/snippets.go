package snippets

import (
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

type List struct {
	app   ui.Host
	list  widget.List
	rows  map[string]*widget.Clickable
	add   widget.Clickable
	empty widget.Clickable
}

func NewList(app ui.Host) *List {
	return &List{app: app, rows: map[string]*widget.Clickable{}}
}

func (list *List) Title() string { return "Snippets" }

func (list *List) Actions() []ui.Action {
	if len(list.app.Data().Snippets) == 0 {
		return nil
	}

	return []ui.Action{{Name: "Add snippet", Icon: icons.Add, Click: &list.add, Do: func() { list.app.Push(NewEditor(list.app, vault.Snippet{})) }}}
}

func (list *List) Layout(gtx Context) Dimensions {
	toolkit := list.app.Kit()
	all := list.app.Data().Snippets

	if list.add.Clicked(gtx) || list.empty.Clicked(gtx) {
		list.app.Push(NewEditor(list.app, vault.Snippet{}))
	}

	for _, snippet := range all {
		if button := list.rows[snippet.ID]; button != nil && button.Clicked(gtx) {
			list.app.Push(NewEditor(list.app, snippet))
		}
	}

	if len(all) == 0 {
		return ui.Empty(gtx, toolkit, icons.Snippet, "No snippets",
			"Save commands you run often and send them to a session from the terminal menu.",
			func(gtx Context) Dimensions {
				return ui.Button(gtx, toolkit, &list.empty, ui.Primary, icons.Add, "Add snippet", true)
			})
	}

	rows := make([]ui.Widget, len(all))

	for index, snippet := range all {
		clk := list.rows[snippet.ID]

		if clk == nil {
			clk = new(widget.Clickable)
			list.rows[snippet.ID] = clk
		}

		rows[index] = func(gtx Context) Dimensions {
			return ui.Row(gtx, toolkit, clk, ui.RowOpts{Title: Label(snippet), Subtitle: firstLine(snippet.Command), Mono: true, Chevron: true})
		}
	}

	return ui.Page(gtx, &list.list, func(gtx Context) Dimensions { return ui.Section(gtx, toolkit, "", rows...) })
}

type Editor struct {
	app     ui.Host
	snippet vault.Snippet
	label   widget.Editor
	command widget.Editor
	save    widget.Clickable
	remove  widget.Clickable
	list    widget.List
	tried   bool
}

func NewEditor(app ui.Host, snippet vault.Snippet) *Editor {
	editor := &Editor{app: app, snippet: snippet}
	ui.SetupField(&editor.label, key.HintAny, false)
	editor.command.InputHint = key.HintPassword
	editor.label.SetText(snippet.Label)
	editor.command.SetText(snippet.Command)
	return editor
}

func (editor *Editor) Title() string {
	if editor.snippet.ID == "" {
		return "New snippet"
	}

	return "Edit snippet"
}

func (editor *Editor) Actions() []ui.Action {
	return []ui.Action{{Name: "Save", Icon: icons.Check, Click: &editor.save, Do: editor.submit, Primary: true}}
}

func (editor *Editor) Layout(gtx Context) Dimensions {
	toolkit := editor.app.Kit()

	if editor.remove.Clicked(gtx) {
		editor.confirmDelete()
	}

	empty := editor.tried && strings.TrimSpace(editor.command.Text()) == ""
	help := "Each line is sent as you'd type it, followed by Enter."

	if empty {
		help = "Write the command to send."
	}

	children := []ui.Widget{
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.FormRow(gtx, toolkit, "Name", &editor.label, ui.FormOpts{Hint: "Disk usage"})
				},
			)
		},
		func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Section(gtx, toolkit, "Command",
						func(gtx Context) Dimensions {
							return ui.FormArea(gtx, toolkit, &editor.command, ui.FormOpts{Hint: "df -h", Mono: true})
						},
					)
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					tint := toolkit.Th.TextMuted

					if empty {
						tint = toolkit.Th.Danger
					}

					return layout.Inset{Left: 4, Top: 8}.Layout(gtx, func(gtx Context) Dimensions {
						return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextCaption, Color: tint, MaxLines: 3}, help)
					})
				}),
			)
		},
	}

	if editor.snippet.ID != "" {
		children = append(children, func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.ActionRow(gtx, toolkit, &editor.remove, icons.Delete, "Delete snippet", ui.Destructive)
				},
			)
		})
	}

	return ui.Page(gtx, &editor.list, children...)
}

func (editor *Editor) submit() {
	editor.tried = true
	cmd := strings.TrimRight(editor.command.Text(), "\n ")

	if strings.TrimSpace(cmd) == "" {
		return
	}

	snippet := editor.snippet
	snippet.Label = strings.TrimSpace(editor.label.Text())
	snippet.Command = cmd

	if _, err := editor.app.Vault().SaveSnippet(snippet); err != nil {
		editor.app.Notify("Couldn't save the snippet", ui.Sentence(err))
		return
	}

	editor.app.Pop()
}

func (editor *Editor) confirmDelete() {
	editor.app.Ask(&ui.Dialog{
		Title:   "Delete " + Label(editor.snippet) + "?",
		Confirm: "Delete",
		Cancel:  "Cancel",
		Danger:  true,
		Reply: func(ok bool, _ string) {
			if !ok {
				return
			}

			if err := editor.app.Vault().DeleteSnippet(editor.snippet.ID); err != nil {
				editor.app.Notify("Couldn't delete the snippet", ui.Sentence(err))
				return
			}

			editor.app.Pop()
		},
	})
}

func Label(snippet vault.Snippet) string {
	if snippet.Label != "" {
		return snippet.Label
	}

	return firstLine(snippet.Command)
}

func Payload(snippet vault.Snippet) string {
	lines := strings.Split(strings.ReplaceAll(snippet.Command, "\r\n", "\n"), "\n")
	return strings.Join(lines, "\r") + "\r"
}

func firstLine(text string) string {
	line, rest, _ := strings.Cut(text, "\n")

	if rest != "" {
		count := strings.Count(rest, "\n") + 1
		return line + " (+" + strconv.Itoa(count) + ")"
	}

	return line
}
