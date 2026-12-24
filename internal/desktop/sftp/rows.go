package sftp

import (
	"fmt"
	"image"
	"path"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/effect"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/format"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	sizeColumn   = unit.Dp(64)
	dateColumn   = unit.Dp(96)
	dateFrom     = unit.Dp(360)
	statusHeight = unit.Dp(30)
)

type menuEntry struct {
	action int
	item   kit.MenuItem
}

func entryMenu(picked []sshx.Entry) []menuEntry {
	remove := []menuEntry{
		{sftpMenuSep, kit.Separator()},
		{sftpMenuDelete, kit.MenuItem{Label: "Delete", Icon: icons.Delete, Danger: true, Shortcut: "Del"}},
	}

	if len(picked) > 1 {
		return append([]menuEntry{
			{sftpMenuDownload, kit.MenuItem{Label: fmt.Sprintf("Download %d items", len(picked)), Icon: icons.Download}},
			{sftpMenuCopyPath, kit.MenuItem{Label: "Copy paths", Icon: icons.Copy}},
		}, remove...)
	}

	first := menuEntry{sftpMenuEdit, kit.MenuItem{Label: "Edit", Icon: icons.Edit}}

	if picked[0].Folder() {
		first = menuEntry{sftpMenuOpen, kit.MenuItem{Label: "Open", Icon: icons.FolderOpen}}
	}

	return append([]menuEntry{
		first,
		{sftpMenuDownload, kit.MenuItem{Label: "Download…", Icon: icons.Download}},
		{sftpMenuCopyPath, kit.MenuItem{Label: "Copy path", Icon: icons.Copy}},
		{sftpMenuRename, kit.MenuItem{Label: "Rename", Icon: icons.Edit, Shortcut: "F2"}},
		{sftpMenuProps, kit.MenuItem{Label: "Properties", Icon: icons.Settings, Shortcut: "Alt+Enter"}},
	}, remove...)
}

func (panel *Panel) openMenu(entries []sshx.Entry, at image.Point) {
	panel.picks = panel.sel.of(entries)

	if len(panel.picks) == 0 {
		return
	}

	panel.actions = panel.actions[:0]
	var items []kit.MenuItem

	for _, entry := range entryMenu(panel.picks) {
		panel.actions = append(panel.actions, entry.action)
		items = append(items, entry.item)
	}

	panel.menu.Open(items, at)
}

func (panel *Panel) entryRow(app base.Host, gtx Context, conn *sftpConn, cwd string, entries []sshx.Entry, entry sshx.Entry, flight *flight) Dimensions {
	ui := app.Kit()
	th := ui.Th
	row := panel.rows[entry.Name]

	if row == nil {
		row = &kit.Row{}
		panel.rows[entry.Name] = row
	}

	ev := row.Update(gtx)

	if ev.Click {
		panel.sel.click(entries, entry.Name, ev.Modifiers)
		gtx.Execute(key.FocusCmd{Tag: panel})
	}

	if ev.DoubleClick && ev.Modifiers == 0 {
		if entry.Folder() {
			panel.load(app, conn, path.Join(cwd, entry.Name))
		} else {
			go panel.downloadFile(app, conn, path.Join(cwd, entry.Name))
		}
	}

	if ev.Context {
		if !panel.sel.has(entry.Name) {
			panel.sel.only(entry.Name)
		}

		panel.openMenu(entries, ev.At.Add(image.Pt(0, gtx.Dp(4))))
		panel.menuRow = entry.Name
	}

	dims := panel.fileRow(app, gtx, row, entry, flight, th.RowHeight)
	panel.trackDrag(app, gtx, conn, cwd, entry, dims.Size)

	if panel.menuRow == entry.Name {
		ui.Menu(gtx, &panel.menu)
	}

	return dims
}

func (panel *Panel) ghostRow(app base.Host, gtx Context, entry sshx.Entry, flight *flight) Dimensions {
	row := panel.rows[entry.Name]

	if row == nil {
		row = &kit.Row{}
		panel.rows[entry.Name] = row
	}

	grown := flight.appear.Animate(gtx, 1, kit.Slow)
	height := max(unit.Dp(float32(app.Kit().Th.RowHeight)*grown), 1)
	defer clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, grown).Pop()
	return panel.fileRow(app, gtx, row, entry, flight, height)
}

func (panel *Panel) fileRow(app base.Host, gtx Context, line *kit.Row, entry sshx.Entry, flight *flight, height unit.Dp) Dimensions {
	ui := app.Kit()
	th := ui.Th
	icon, tint := entryStyle(th, entry)
	wide := gtx.Constraints.Max.X >= gtx.Dp(dateFrom)
	byDate := app.Settings().SFTPSort == config.SFTPSortModified
	row := effect.Row{Done: true, Since: effect.Linger}

	if flight != nil && flight.showing(gtx.Now) {
		row = flight.row(gtx, app.Settings().UploadEffect, entry)
		row.Under(gtx, th, image.Pt(gtx.Constraints.Max.X, gtx.Dp(height)))
	}

	return ui.Row(gtx, line, kit.RowOpts{Selected: panel.sel.has(entry.Name), Focused: true, Height: height}, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return row.Icon(gtx, th, icon, tint) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				if row.Done {
					return entryName(ui, gtx, entry)
				}

				return row.Label(ui, gtx)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if row.Done {
					return entryColumns(ui, gtx, entry, wide, byDate)
				}

				return row.Detail(ui, gtx)
			}),
		)
	})
}

func entryColumns(ui *kit.Kit, gtx Context, entry sshx.Entry, wide, byDate bool) Dimensions {
	size := format.Size(entry.Size)

	if entry.Folder() {
		size = ""
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			if !wide && !byDate {
				return Dimensions{}
			}

			return column(ui, gtx, dateColumn, format.FileTime(entry.ModTime))
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if !wide && (byDate || size == "") {
				return Dimensions{}
			}

			return column(ui, gtx, sizeColumn, size)
		}),
	)
}

func nameWeight(entry sshx.Entry) font.Weight {
	if entry.Folder() {
		return font.Medium
	}

	return font.Normal
}

func entryName(ui *kit.Kit, gtx Context, entry sshx.Entry) Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Weight: nameWeight(entry), MaxLines: 1}, entry.Name)
		}),
		layout.Flexed(1, func(gtx Context) Dimensions {
			if entry.Target == "" {
				return Dimensions{}
			}

			return layout.Inset{Left: 6}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextFaint, MaxLines: 1}, "→ "+entry.Target)
			})
		}),
	)
}

func column(ui *kit.Kit, gtx Context, width unit.Dp, value string) Dimensions {
	px := gtx.Dp(width)
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = px, px
	return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextMuted, MaxLines: 1, Align: text.End}, value)
}

func (panel *Panel) statusLine(app base.Host, gtx Context, entries []sshx.Entry, all int, loading bool) Dimensions {
	ui := app.Kit()
	th := ui.Th
	picked := panel.sel.of(entries)
	color := th.TextFaint

	if len(picked) > 0 && !loading {
		color = th.TextMuted
	}

	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	gtx.Constraints.Min.Y = gtx.Dp(statusHeight)
	children := []layout.FlexChild{
		layout.Flexed(1, func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: color, MaxLines: 1}, summary(picked, len(entries), all, loading))
		}),
	}

	if len(picked) > 0 && !loading {
		children = append(children,
			layout.Rigid(func(gtx Context) Dimensions {
				return tipped(ui, gtx, &panel.download, "Download", "", kit.TipBelowStart, func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &panel.download, icons.Download, false, 26, 16, th.TextMuted)
				})
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				return tipped(ui, gtx, &panel.trash, "Delete", "Del", kit.TipBelowStart, func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &panel.trash, icons.Delete, false, 26, 16, th.Danger)
				})
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				return tipped(ui, gtx, &panel.unselect, "Clear selection", "Esc", kit.TipBelowStart, func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &panel.unselect, icons.Close, false, 26, 14, th.TextMuted)
				})
			}),
		)
	}

	return layout.Inset{Left: 14, Right: 8, Bottom: 2}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}
