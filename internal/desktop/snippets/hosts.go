package snippets

import (
	"sort"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const pickerListHeight = 320

type HostPicker struct {
	app     base.Host
	snippet vault.Snippet
	hosts   []vault.Host
	checks  []widget.Bool
	list    layout.List
	dlg     kit.Dialog
	run     widget.Clickable
	cancel  widget.Clickable
}

func NewHostPicker(app base.Host, snippet vault.Snippet) *HostPicker {
	hosts := app.Vault().Snapshot().Hosts

	sort.SliceStable(hosts, func(index, next int) bool {
		if hosts[index].Group != hosts[next].Group {
			return strings.ToLower(hosts[index].Group) < strings.ToLower(hosts[next].Group)
		}

		return strings.ToLower(hosts[index].Title()) < strings.ToLower(hosts[next].Title())
	})

	picker := &HostPicker{app: app, snippet: snippet, hosts: hosts, checks: make([]widget.Bool, len(hosts))}
	picker.list.Axis = layout.Vertical
	return picker
}

func (picker *HostPicker) Dialog() *kit.Dialog {
	return &picker.dlg
}

func (picker *HostPicker) selected() []string {
	var ids []string

	for index, toggle := range picker.checks {
		if toggle.Value {
			ids = append(ids, picker.hosts[index].ID)
		}
	}

	return ids
}

func (picker *HostPicker) Layout(gtx Context) bool {
	ui := picker.app.Kit()
	th := ui.Th
	ids := picker.selected()

	if picker.cancel.Clicked(gtx) {
		return true
	}

	if picker.run.Clicked(gtx) && len(ids) > 0 {
		picker.app.RunSnippetOn(picker.snippet, ids)
		return true
	}

	label := "Run"

	if len(ids) > 1 {
		label = "Run on " + strconv.Itoa(len(ids)) + " hosts"
	}

	return ui.Dialog(gtx, &picker.dlg, kit.DialogOpts{
		Title:    "Run “" + picker.snippet.Label + "” on…",
		Subtitle: "Each host opens in its own pane of a new tab.",
		Width:    440,
		Body: func(gtx Context) Dimensions {
			if len(picker.hosts) == 0 {
				return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted}, "There are no hosts yet.")
			}

			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(pickerListHeight))
			return picker.list.Layout(gtx, len(picker.hosts), func(gtx Context, index int) Dimensions {
				host := picker.hosts[index]
				text := host.Title()

				if host.Group != "" {
					text = host.Group + " / " + text
				}

				return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Checkbox(gtx, &picker.checks[index], text)
				})
			})
		},
		Footer: kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &picker.cancel, kit.Ghost, nil, "Cancel") },
			func(gtx Context) Dimensions { return ui.Button(gtx, &picker.run, kit.Primary, icons.Play, label) },
		),
	})
}
