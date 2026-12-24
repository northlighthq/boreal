package terminal

import (
	"image/color"
	"strconv"
	"time"

	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/session"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

type item struct {
	open widget.Clickable
	more widget.Clickable
}

type List struct {
	app   Host
	list  widget.List
	items map[*Session]*item
	count int
}

func NewList(app Host) *List {
	return &List{app: app, items: map[*Session]*item{}}
}

func (list *List) Title() string { return "Sessions" }

func (list *List) Subtitle() string {
	switch list.count {
	case 0:
		return ""
	case 1:
		return "1 open"
	}

	return strconv.Itoa(list.count) + " open"
}

func (list *List) Layout(gtx Context) Dimensions {
	toolkit := list.app.Kit()
	all := list.app.Sessions()
	list.count = len(all)

	for entry, it := range list.items {
		if !contains(all, entry) {
			delete(list.items, entry)
			continue
		}

		if it.open.Clicked(gtx) {
			list.app.Open(entry)
		}

		if it.more.Clicked(gtx) {
			list.app.ShowSheet(&ui.Sheet{
				Title:    entry.Host.Title(),
				Subtitle: entry.Host.Address,
				Items: []ui.SheetItem{
					{Icon: icons.Terminal, Label: "Open", Do: func() { list.app.Open(entry) }},
					{Icon: icons.Refresh, Label: "Reconnect", Do: func() { entry.Sess.Reconnect() }},
					{Icon: icons.LucideUnplug, Label: "Disconnect", Danger: true, Do: func() { list.app.Close(entry) }},
				},
			})
		}
	}

	if len(all) == 0 {
		return ui.Empty(gtx, toolkit, icons.Terminal, "No open sessions", "Connect to a host and its terminal stays here while you switch between servers.")
	}

	rows := make([]ui.Widget, len(all))

	for index, entry := range all {
		it := list.items[entry]

		if it == nil {
			it = new(item)
			list.items[entry] = it
		}

		rows[index] = func(gtx Context) Dimensions { return list.row(gtx, toolkit, entry, it) }
	}

	return ui.Page(gtx, &list.list, func(gtx Context) Dimensions { return ui.Section(gtx, toolkit, "", rows...) })
}

func (list *List) row(gtx Context, toolkit *kit.Kit, entry *Session, it *item) Dimensions {
	th := toolkit.Th
	label, tint := StatusText(toolkit, entry)

	if entry.State() == session.Connected {
		label = "Connected · " + since(entry.Opened)
	}

	return ui.Row(gtx, toolkit, &it.open, ui.RowOpts{
		Lead:     ui.TileFor(toolkit, icons.Terminal, color.NRGBA{}),
		Title:    entry.Host.Title(),
		Subtitle: label,
		Dot:      tint,
		Trailing: func(gtx Context) Dimensions {
			return ui.IconButton(gtx, toolkit, &it.more, icons.LucideMore, "Options", th.TextFaint)
		},
	})
}

func contains(all []*Session, entry *Session) bool {
	for _, opened := range all {
		if opened == entry {
			return true
		}
	}

	return false
}

func since(moment time.Time) string {
	elapsed := time.Since(moment)

	switch {
	case elapsed < time.Minute:
		return "just now"
	case elapsed < time.Hour:
		return strconv.Itoa(int(elapsed.Minutes())) + " min"
	}

	return strconv.Itoa(int(elapsed.Hours())) + " h"
}
