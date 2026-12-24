package settings

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
	"github.com/northlighthq/windgate/internal/platform/sound"
)

const (
	triggerScopeWeight = 1.4
	scopeAll           = "All sessions"
	scopeLocal         = "Local terminals"
	scopeRemoved       = "Removed host"
	noHighlight        = "No color"
)

var triggerColorLabels = []string{noHighlight, "Red", "Yellow", "Green", "Blue", "Magenta", "Cyan"}

type triggerRow struct {
	id      string
	pattern widget.Editor
	scope   kit.Select
	color   kit.Select
	notify  widget.Bool
	sound   widget.Bool
	remove  widget.Clickable
}

type triggers struct {
	rows   []*triggerRow
	add    widget.Clickable
	scopes []string
	labels []string
	saved  []vault.Trigger
}

func (tr *triggers) load(app base.Host) {
	data := app.Vault().Snapshot()
	tr.saved = data.Triggers
	tr.scopes = []string{"", vault.TriggerLocal}
	tr.labels = []string{scopeAll, scopeLocal}

	for _, host := range data.Hosts {
		tr.scopes = append(tr.scopes, host.ID)
		tr.labels = append(tr.labels, host.Title())
	}

	for _, trigger := range data.Triggers {
		if !slices.Contains(tr.scopes, trigger.HostID) {
			tr.scopes = append(tr.scopes, trigger.HostID)
			tr.labels = append(tr.labels, scopeRemoved)
		}
	}

	tr.rows = tr.rows[:0]

	for _, trigger := range data.Triggers {
		tr.rows = append(tr.rows, tr.newRow(trigger))
	}
}

func (tr *triggers) newRow(trigger vault.Trigger) *triggerRow {
	row := &triggerRow{id: trigger.ID}
	dialogs.SingleLine(&row.pattern)
	row.pattern.SetText(trigger.Pattern)
	row.scope.Value = max(slices.Index(tr.scopes, trigger.HostID), 0)
	row.color.Value = slices.Index(vault.TriggerColors, trigger.Color) + 1
	row.notify.Value = trigger.Notify
	row.sound.Value = trigger.Sound
	return row
}

func (tr *triggers) collect() []vault.Trigger {
	out := make([]vault.Trigger, 0, len(tr.rows))

	for _, triggerRow := range tr.rows {
		trigger := vault.Trigger{
			ID:      triggerRow.id,
			Pattern: strings.TrimSpace(triggerRow.pattern.Text()),
			HostID:  tr.scopes[triggerRow.scope.Value],
			Notify:  triggerRow.notify.Value,
			Sound:   triggerRow.sound.Value,
		}

		if triggerRow.color.Value > 0 {
			trigger.Color = vault.TriggerColors[triggerRow.color.Value-1]
		}

		if trigger.Pattern == "" {
			continue
		}

		out = append(out, trigger)
	}

	return out
}

func (tr *triggers) changed() bool {
	return !slices.Equal(tr.collect(), tr.saved)
}

func (tr *triggers) update(gtx Context) {
	if tr.add.Clicked(gtx) {
		triggerRow := tr.newRow(vault.Trigger{ID: vault.NewID(), Color: vault.TriggerRed, Notify: true})
		tr.rows = append(tr.rows, triggerRow)
		gtx.Execute(key.FocusCmd{Tag: &triggerRow.pattern})
	}

	tr.rows = slices.DeleteFunc(tr.rows, func(triggerRow *triggerRow) bool { return triggerRow.remove.Clicked(gtx) })
}

func (dialog *Dialog) triggersPage(app base.Host, gtx Context) []layout.FlexChild {
	ui := app.Kit()
	th := ui.Th
	tr := &dialog.trig
	tr.update(gtx)

	children := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 18}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3},
					"Highlight, notify or play a sound when a line of terminal output matches. Patterns are regular expressions and ignore case.")
			})
		}),
	}

	for _, triggerRow := range tr.rows {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx Context) Dimensions { return tr.row(app, gtx, triggerRow) })
		}))
	}

	add := func(gtx Context) Dimensions { return ui.Button(gtx, &tr.add, kit.Secondary, icons.Add, "Add trigger") }

	if len(tr.rows) == 0 {
		section := page{ui: ui}
		return append(children, layout.Rigid(func(gtx Context) Dimensions {
			return section.card(gtx, []layout.Widget{section.item("No triggers yet", "For example, highlight every line with ERROR, or play a sound when a build finishes.", add)})
		}))
	}

	return append(children, layout.Rigid(func(gtx Context) Dimensions {
		return layout.W.Layout(gtx, add)
	}))
}

func (tr *triggers) row(app base.Host, gtx Context, triggerRow *triggerRow) Dimensions {
	th := app.Kit().Th
	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(12).Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return tr.rowContent(app, gtx, triggerRow)
	})
	call := macro.Stop()
	kit.Border(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(th.Radius), 1, th.FieldLine)
	call.Add(gtx.Ops)
	return dims
}

func (tr *triggers) rowContent(app base.Host, gtx Context, triggerRow *triggerRow) Dimensions {
	ui := app.Kit()
	th := ui.Th
	text := strings.TrimSpace(triggerRow.pattern.Text())
	_, err := vault.Trigger{Pattern: text}.Compile()
	invalid := err != nil && text != ""

	sel := func(choices *kit.Select, labels []string) layout.Widget {
		return func(gtx Context) Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return ui.Select(gtx, choices, labels)
		}
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.Field(gtx, &triggerRow.pattern, kit.FieldOpts{Hint: "error|failed|password:", Mono: true, Invalid: invalid})
				}),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &triggerRow.remove, icons.Delete, false, 30, 16, th.TextMuted)
				}),
			)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if !invalid {
				return Dimensions{}
			}

			return layout.Inset{Top: 6}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Danger, MaxLines: 2}, "This isn't a valid regular expression.")
			})
		}),
		layout.Rigid(kit.Gap(10)),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(triggerScopeWeight, sel(&triggerRow.scope, tr.labels)),
				layout.Rigid(kit.Gap(8)),
				layout.Flexed(1, sel(&triggerRow.color, triggerColorLabels)),
				layout.Rigid(kit.Gap(16)),
				layout.Rigid(func(gtx Context) Dimensions { return ui.Checkbox(gtx, &triggerRow.notify, "Notify") }),
				layout.Rigid(func(gtx Context) Dimensions {
					if !sound.Available {
						return Dimensions{}
					}

					return layout.Inset{Left: 16}.Layout(gtx, func(gtx Context) Dimensions { return ui.Checkbox(gtx, &triggerRow.sound, "Sound") })
				}),
			)
		}),
	)
}
