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

func (p *Panel) openMenu(entries []sshx.Entry, at image.Point) {
	p.picks = p.sel.of(entries)

	if len(p.picks) == 0 {
		return
	}

	p.actions = p.actions[:0]
	var items []kit.MenuItem

	for _, entry := range entryMenu(p.picks) {
		p.actions = append(p.actions, entry.action)
		items = append(items, entry.item)
	}

	p.menu.Open(items, at)
}

func (p *Panel) entryRow(a base.Host, gtx C, c *sftpConn, cwd string, entries []sshx.Entry, e sshx.Entry, f *flight) D {
	k := a.Kit()
	th := k.Th
	r := p.rows[e.Name]

	if r == nil {
		r = &kit.Row{}
		p.rows[e.Name] = r
	}

	ev := r.Update(gtx)

	if ev.Click {
		p.sel.click(entries, e.Name, ev.Modifiers)
		gtx.Execute(key.FocusCmd{Tag: p})
	}

	if ev.DoubleClick && ev.Modifiers == 0 {
		if e.Folder() {
			p.load(a, c, path.Join(cwd, e.Name))
		} else {
			go p.downloadFile(a, c, path.Join(cwd, e.Name))
		}
	}

	if ev.Context {
		if !p.sel.has(e.Name) {
			p.sel.only(e.Name)
		}

		p.openMenu(entries, ev.At.Add(image.Pt(0, gtx.Dp(4))))
		p.menuRow = e.Name
	}

	dims := p.fileRow(a, gtx, r, e, f, th.RowHeight)
	p.trackDrag(a, gtx, c, cwd, e, dims.Size)

	if p.menuRow == e.Name {
		k.Menu(gtx, &p.menu)
	}

	return dims
}

func (p *Panel) ghostRow(a base.Host, gtx C, e sshx.Entry, f *flight) D {
	r := p.rows[e.Name]

	if r == nil {
		r = &kit.Row{}
		p.rows[e.Name] = r
	}

	grown := f.appear.Animate(gtx, 1, kit.Slow)
	height := max(unit.Dp(float32(a.Kit().Th.RowHeight)*grown), 1)
	defer clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, grown).Pop()
	return p.fileRow(a, gtx, r, e, f, height)
}

func (p *Panel) fileRow(a base.Host, gtx C, r *kit.Row, e sshx.Entry, f *flight, height unit.Dp) D {
	k := a.Kit()
	th := k.Th
	icon, tint := entryStyle(th, e)
	wide := gtx.Constraints.Max.X >= gtx.Dp(dateFrom)
	byDate := a.Settings().SFTPSort == config.SFTPSortModified
	row := effect.Row{Done: true, Since: effect.Linger}

	if f != nil && f.showing(gtx.Now) {
		row = f.row(gtx, a.Settings().UploadEffect, e)
		row.Under(gtx, th, image.Pt(gtx.Constraints.Max.X, gtx.Dp(height)))
	}

	return k.Row(gtx, r, kit.RowOpts{Selected: p.sel.has(e.Name), Focused: true, Height: height}, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return row.Icon(gtx, th, icon, tint) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx C) D {
				if row.Done {
					return entryName(k, gtx, e)
				}

				return row.Label(k, gtx)
			}),
			layout.Rigid(func(gtx C) D {
				if row.Done {
					return entryColumns(k, gtx, e, wide, byDate)
				}

				return row.Detail(k, gtx)
			}),
		)
	})
}

func entryColumns(k *kit.Kit, gtx C, e sshx.Entry, wide, byDate bool) D {
	size := format.Size(e.Size)

	if e.Folder() {
		size = ""
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if !wide && !byDate {
				return D{}
			}

			return column(k, gtx, dateColumn, format.FileTime(e.ModTime))
		}),
		layout.Rigid(func(gtx C) D {
			if !wide && (byDate || size == "") {
				return D{}
			}

			return column(k, gtx, sizeColumn, size)
		}),
	)
}

func nameWeight(e sshx.Entry) font.Weight {
	if e.Folder() {
		return font.Medium
	}

	return font.Normal
}

func entryName(k *kit.Kit, gtx C, e sshx.Entry) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Weight: nameWeight(e), MaxLines: 1}, e.Name) }),
		layout.Flexed(1, func(gtx C) D {
			if e.Target == "" {
				return D{}
			}

			return layout.Inset{Left: 6}.Layout(gtx, func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: k.Th.TextSizeSmall, Color: k.Th.TextFaint, MaxLines: 1}, "→ "+e.Target)
			})
		}),
	)
}

func column(k *kit.Kit, gtx C, width unit.Dp, value string) D {
	px := gtx.Dp(width)
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = px, px
	return k.Label(gtx, kit.TextStyle{Size: k.Th.TextSizeSmall, Color: k.Th.TextMuted, MaxLines: 1, Align: text.End}, value)
}

func (p *Panel) statusLine(a base.Host, gtx C, entries []sshx.Entry, all int, loading bool) D {
	k := a.Kit()
	th := k.Th
	picked := p.sel.of(entries)
	color := th.TextFaint

	if len(picked) > 0 && !loading {
		color = th.TextMuted
	}

	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	gtx.Constraints.Min.Y = gtx.Dp(statusHeight)
	children := []layout.FlexChild{
		layout.Flexed(1, func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: color, MaxLines: 1}, summary(picked, len(entries), all, loading))
		}),
	}

	if len(picked) > 0 && !loading {
		children = append(children,
			layout.Rigid(func(gtx C) D {
				return tipped(k, gtx, &p.download, "Download", "", kit.TipBelowStart, func(gtx C) D {
					return k.IconButtonSized(gtx, &p.download, icons.Download, false, 26, 16, th.TextMuted)
				})
			}),
			layout.Rigid(func(gtx C) D {
				return tipped(k, gtx, &p.trash, "Delete", "Del", kit.TipBelowStart, func(gtx C) D {
					return k.IconButtonSized(gtx, &p.trash, icons.Delete, false, 26, 16, th.Danger)
				})
			}),
			layout.Rigid(func(gtx C) D {
				return tipped(k, gtx, &p.unselect, "Clear selection", "Esc", kit.TipBelowStart, func(gtx C) D {
					return k.IconButtonSized(gtx, &p.unselect, icons.Close, false, 26, 14, th.TextMuted)
				})
			}),
		)
	}

	return layout.Inset{Left: 14, Right: 8, Bottom: 2}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}
