package snippets

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

const (
	snipMenuRun = iota
	snipMenuPaste
	snipMenuRunOn
	snipMenuSep1
	snipMenuEdit
	snipMenuSep2
	snipMenuDelete
)

type Panel struct {
	enter kit.Entrance
	app   base.Host

	add      widget.Clickable
	emptyAdd widget.Clickable
	list     kit.ScrollList
	menu     kit.Menu
	rows     map[string]*kit.Row
	run      map[string]*widget.Clickable
	snippets []vault.Snippet
	menuSnip vault.Snippet
}

func (panel *Panel) Title() string     { return "Snippets" }
func (panel *Panel) Icon() *icons.Icon { return icons.CodeOutline }
func (panel *Panel) Side() base.Side   { return base.Right }
func (panel *Panel) Shortcut() string  { return "Alt+4" }

func (panel *Panel) Refresh() {
	app := panel.app
	panel.snippets = app.Vault().Snapshot().Snippets
}

func (panel *Panel) Actions(gtx Context) Dimensions {
	app := panel.app

	if panel.add.Clicked(gtx) {
		app.OpenIn(panel, NewEditor(app, vault.Snippet{}))
	}

	return app.Kit().IconButtonSized(gtx, &panel.add, icons.Add, false, 26, 18, app.Kit().Th.TextMuted)
}

func (panel *Panel) Body(gtx Context) Dimensions {
	defer panel.enter.Ready()

	app := panel.app
	ui := app.Kit()
	th := app.Kit().Th

	if panel.rows == nil {
		panel.rows = map[string]*kit.Row{}
		panel.run = map[string]*widget.Clickable{}
	}

	panel.handleMenu(app)

	if len(panel.snippets) == 0 {
		if panel.emptyAdd.Clicked(gtx) {
			app.OpenIn(panel, NewEditor(app, vault.Snippet{}))
		}

		return app.Kit().EmptyState(gtx, icons.Snippet, "No snippets",
			"Save commands you run often and launch them in any session with one click.",
			func(gtx Context) Dimensions {
				return ui.Button(gtx, &panel.emptyAdd, kit.Secondary, icons.Add, "New snippet")
			},
		)
	}

	shown := kit.Track(&panel.enter, panel.snippets, func(snippet vault.Snippet) string { return snippet.ID })
	dims := ui.List(gtx, &panel.list, len(shown), func(gtx Context, index int) Dimensions {
		return panel.enter.Layout(gtx, shown[index].ID, func(gtx Context) Dimensions {
			snippet := shown[index]
			row := panel.rows[snippet.ID]

			if row == nil {
				row = &kit.Row{}
				panel.rows[snippet.ID] = row
				panel.run[snippet.ID] = &widget.Clickable{}
			}

			run := panel.run[snippet.ID]

			if run.Clicked(gtx) {
				app.RunSnippet(snippet, true)
			}

			ev := row.Update(gtx)

			if ev.DoubleClick {
				app.RunSnippet(snippet, true)
			}

			if ev.Context {
				panel.menuSnip = snippet
				panel.menu.Open([]kit.MenuItem{
					snipMenuRun:    {Label: "Run", Icon: icons.Play},
					snipMenuPaste:  {Label: "Paste without running", Icon: icons.Paste},
					snipMenuRunOn:  {Label: "Run on hosts…", Icon: icons.Server},
					snipMenuSep1:   kit.Separator(),
					snipMenuEdit:   {Label: "Edit…", Icon: icons.Edit},
					snipMenuSep2:   kit.Separator(),
					snipMenuDelete: {Label: "Delete", Icon: icons.Delete, Danger: true},
				}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
			}

			return ui.Row(gtx, row, kit.RowOpts{Height: 62}, func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions { return icons.Snippet.Layout(gtx, 18, th.TextMuted) }),
					layout.Rigid(kit.Gap(10)),
					layout.Flexed(1, func(gtx Context) Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx Context) Dimensions {
								hint := snippet.Shortcut

								if hint == "" {
									hint = snippet.Trigger
								}

								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx Context) Dimensions {
										return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, snippet.Label)
									}),
									layout.Rigid(func(gtx Context) Dimensions {
										if hint == "" {
											return Dimensions{}
										}

										return layout.Inset{Left: 8}.Layout(gtx, func(gtx Context) Dimensions { return ui.Badge(gtx, hint, th.TextMuted) })
									}),
								)
							}),
							layout.Rigid(kit.Gap(4)),
							layout.Rigid(func(gtx Context) Dimensions {
								preview := strings.ReplaceAll(snippet.Command, "\n", " · ")
								return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextFaint, Mono: true, MaxLines: 1}, preview)
							}),
						)
					}),
					layout.Rigid(func(gtx Context) Dimensions {
						if !row.Hovered() && !run.Hovered() {
							return Dimensions{}
						}

						return ui.IconButtonSized(gtx, run, icons.Play, false, 22, 16, th.TextMuted)
					}),
				)
			})
		})
	})

	ui.Menu(gtx, &panel.menu)
	return dims
}

func (panel *Panel) handleMenu(app base.Host) {
	index, ok := panel.menu.Chosen()

	if !ok {
		return
	}

	snippet := panel.menuSnip

	switch index {
	case snipMenuRun:
		app.RunSnippet(snippet, true)
	case snipMenuPaste:
		app.RunSnippet(snippet, false)
	case snipMenuRunOn:
		app.Open(NewHostPicker(app, snippet))
	case snipMenuEdit:
		app.OpenIn(panel, NewEditor(app, snippet))
	case snipMenuDelete:
		app.Open(dialogs.NewConfirm(app.Kit(), "Delete this snippet?", "“"+snippet.Label+"” will be removed from your snippets.", "Delete", func() {
			app.Vault().DeleteSnippet(snippet.ID)
		}))
	}
}

func NewEditor(app base.Host, snippet vault.Snippet) *dialogs.Form {
	title := "New snippet"

	if snippet.ID != "" {
		title = "Edit snippet"
	}

	cmd := dialogs.NewField("Command", "sudo systemctl restart nginx", snippet.Command)
	cmd.Multi = true
	cmd.Mono = true

	shortcut := dialogs.NewField("Shortcut", "Ctrl+Alt+F or F23 (optional)", snippet.Shortcut)
	trigger := dialogs.NewField("Trigger", ";;firewall (optional)", snippet.Trigger)
	trigger.Mono = true

	form := dialogs.NewForm(app.Kit(), title, "Save", dialogs.NewField("Name", "Restart nginx", snippet.Label), cmd, shortcut, trigger)
	form.Width = 520
	form.Subtitle = "Run it from the snippets panel, its shortcut, or by typing its trigger in a terminal. Use {{host}}, {{user}}, {{port}} and {{label}} for the host's details, and {{ask:Question}} to be asked when it runs."
	form.OnOK = func(values []string) bool {
		snippet.Label = strings.TrimSpace(values[0])
		snippet.Command = strings.TrimSpace(values[1])
		snippet.Shortcut = ""
		snippet.Trigger = strings.TrimSpace(values[3])

		if snippet.Command == "" {
			return false
		}

		if raw := strings.TrimSpace(values[2]); raw != "" {
			binding, err := ParseShortcut(raw)

			if err != nil {
				app.Toasts().Error("Shortcut not saved", err.Error())
				return false
			}

			snippet.Shortcut = binding.String()
		}

		if snippet.Trigger != "" && !ValidTrigger(snippet.Trigger) {
			app.Toasts().Error("Trigger not saved", errBadTrigger.Error())
			return false
		}

		if other, ok := clash(app.Vault().Snapshot().Snippets, snippet); ok {
			app.Toasts().Error("Already in use", "“"+other.Label+"” uses the same shortcut or trigger.")
			return false
		}

		if snippet.Label == "" {
			snippet.Label = strings.SplitN(snippet.Command, "\n", 2)[0]
		}

		app.Vault().SaveSnippet(snippet)
		return true
	}
	return form
}

func clash(list []vault.Snippet, snippet vault.Snippet) (vault.Snippet, bool) {
	for _, saved := range list {
		if saved.ID == snippet.ID {
			continue
		}

		if snippet.Shortcut != "" && saved.Shortcut == snippet.Shortcut || snippet.Trigger != "" && saved.Trigger == snippet.Trigger {
			return saved, true
		}
	}

	return vault.Snippet{}, false
}

func New(app base.Host) *Panel {
	return &Panel{app: app}
}

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)
