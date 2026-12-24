package hosts

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const ungrouped = "Hosts"

type rowState struct {
	open widget.Clickable
	more widget.Clickable
}

type List struct {
	app    ui.Host
	search widget.Editor
	list   widget.List
	rows   map[string]*rowState
	add    widget.Clickable
	empty  widget.Clickable
	count  int
}

func NewList(app ui.Host) *List {
	list := &List{app: app, rows: map[string]*rowState{}}
	ui.SetupField(&list.search, key.HintAny, false)
	return list
}

func (list *List) Title() string { return "Hosts" }

func (list *List) Subtitle() string {
	switch list.count {
	case 0:
		return ""
	case 1:
		return "1 server"
	}

	return strconv.Itoa(list.count) + " servers"
}

func (list *List) Actions() []ui.Action {
	if list.count == 0 {
		return nil
	}

	return []ui.Action{{Name: "Add host", Icon: icons.Add, Click: &list.add, Do: func() { list.app.Push(NewEditor(list.app, vault.Host{})) }}}
}

func (list *List) Layout(gtx Context) Dimensions {
	toolkit := list.app.Kit()
	all := list.app.Data().Hosts
	list.count = len(all)

	if list.add.Clicked(gtx) || list.empty.Clicked(gtx) {
		list.app.Push(NewEditor(list.app, vault.Host{}))
	}

	for _, host := range all {
		row := list.state(host.ID)

		if row.open.Clicked(gtx) {
			list.app.Connect(host)
		}

		if row.more.Clicked(gtx) {
			list.app.ShowSheet(list.menu(host))
		}
	}

	if len(all) == 0 {
		return ui.Empty(gtx, toolkit, nil, "No hosts yet",
			"Add a server once and connect to it with a tap. Hosts, keys and passwords stay encrypted on this device.",
			func(gtx Context) Dimensions {
				return ui.Button(gtx, toolkit, &list.empty, ui.Primary, icons.Add, "Add host", true)
			})
	}

	query := strings.ToLower(strings.TrimSpace(list.search.Text()))
	groups := group(filter(all, query))
	children := []ui.Widget{func(gtx Context) Dimensions { return ui.Search(gtx, toolkit, &list.search, "Search hosts") }}

	if len(groups) == 0 {
		children = append(children, func(gtx Context) Dimensions {
			return ui.Caption(gtx, toolkit, fmt.Sprintf("Nothing matches “%s”.", list.search.Text()))
		})
	}

	for _, hostGroup := range groups {
		rows := make([]ui.Widget, len(hostGroup.hosts))

		for index, host := range hostGroup.hosts {
			rows[index] = func(gtx Context) Dimensions { return list.row(gtx, host) }
		}

		caption := hostGroup.name

		if len(groups) == 1 && hostGroup.name == ungrouped {
			caption = ""
		}

		meta := ""

		if caption != "" {
			meta = strconv.Itoa(len(hostGroup.hosts))
		}

		children = append(children, func(gtx Context) Dimensions { return ui.SectionMeta(gtx, toolkit, caption, meta, rows...) })
	}

	return ui.Page(gtx, &list.list, children...)
}

func (list *List) row(gtx Context, host vault.Host) Dimensions {
	toolkit := list.app.Kit()
	row := list.state(host.ID)
	ic, tint := Icon(list.app.Settings(), host)

	return ui.Row(gtx, toolkit, &row.open, ui.RowOpts{
		Lead:     ui.TileFor(toolkit, ic, tint),
		Title:    host.Title(),
		Subtitle: Target(host),
		Mono:     true,
		Value:    ui.Ago(host.LastUsed, time.Now()),
		Trailing: func(gtx Context) Dimensions {
			return ui.IconButton(gtx, toolkit, &row.more, icons.LucideMore, "Options", toolkit.Th.TextFaint)
		},
	})
}

func (list *List) menu(host vault.Host) *ui.Sheet {
	return &ui.Sheet{
		Title:    host.Title(),
		Subtitle: Target(host),
		Items: []ui.SheetItem{
			{Icon: icons.Terminal, Label: "Connect", Do: func() { list.app.Connect(host) }},
			{Icon: icons.Edit, Label: "Edit", Do: func() { list.app.Push(NewEditor(list.app, host)) }},
			{Icon: icons.Copy, Label: "Duplicate", Do: func() {
				candidate := host
				candidate.ID, candidate.Label = "", host.Title()+" copy"
				list.app.Push(NewEditor(list.app, candidate))
			}},
			{Icon: icons.Delete, Label: "Delete", Danger: true, Do: func() { confirmDelete(list.app, host, nil) }},
		},
	}
}

func (list *List) state(id string) *rowState {
	row := list.rows[id]

	if row == nil {
		row = new(rowState)
		list.rows[id] = row
	}

	return row
}

func confirmDelete(app ui.Host, host vault.Host, done func()) {
	app.Ask(&ui.Dialog{
		Title:   "Delete " + host.Title() + "?",
		Message: "The host and its saved password are removed from this device. Keys stay in Keys.",
		Confirm: "Delete",
		Cancel:  "Cancel",
		Danger:  true,
		Reply: func(ok bool, _ string) {
			if !ok {
				return
			}

			if err := app.Vault().DeleteHost(host.ID); err != nil {
				app.Notify("Couldn't delete the host", ui.Sentence(err))
				return
			}

			if done != nil {
				done()
			}
		},
	})
}

type hostGroup struct {
	name  string
	hosts []vault.Host
}

func filter(all []vault.Host, query string) []vault.Host {
	if query == "" {
		return all
	}

	var out []vault.Host

	for _, host := range all {
		hay := strings.ToLower(host.Title() + " " + host.Address + " " + host.Username + " " + host.Group + " " + strings.Join(host.Tags, " "))

		if strings.Contains(hay, query) {
			out = append(out, host)
		}
	}

	return out
}

func group(hosts []vault.Host) []hostGroup {
	by := map[string][]vault.Host{}

	for _, host := range hosts {
		name := strings.TrimSpace(host.Group)

		if name == "" {
			name = ungrouped
		}

		by[name] = append(by[name], host)
	}

	out := make([]hostGroup, 0, len(by))

	for name, list := range by {
		slices.SortFunc(list, func(first, second vault.Host) int {
			return cmp.Compare(strings.ToLower(first.Title()), strings.ToLower(second.Title()))
		})
		out = append(out, hostGroup{name: name, hosts: list})
	}

	slices.SortFunc(out, func(first, second hostGroup) int {
		if (first.name == ungrouped) != (second.name == ungrouped) {
			if first.name == ungrouped {
				return 1
			}

			return -1
		}

		return cmp.Compare(strings.ToLower(first.name), strings.ToLower(second.name))
	})

	return out
}

func Target(host vault.Host) string {
	text := sshx.User(host) + "@" + host.Address

	if host.Port != 0 && host.Port != 22 {
		text += ":" + strconv.Itoa(host.Port)
	}

	return text
}
