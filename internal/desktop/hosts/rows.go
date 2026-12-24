package hosts

import (
	"image"
	"image/color"
	"io"
	"math"
	"slices"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

func (panel *Panel) item(app base.Host, gtx Context, it hostItem) Dimensions {
	if it.fold != "" {
		panel.enter.Skip(it.key())
	}

	return panel.enter.Layout(gtx, it.key(), func(gtx Context) Dimensions { return panel.foldedItem(app, gtx, it) })
}

func (it hostItem) key() string {
	switch {
	case it.host != nil:
		return "host:" + it.host.ID
	case it.newDir:
		return "new:" + it.folder
	}

	return "folder:" + it.folder
}

func (panel *Panel) foldedItem(app base.Host, gtx Context, it hostItem) Dimensions {
	shown, folding := panel.foldShown[it.fold]

	if !folding || shown >= 1 {
		return panel.itemRow(app, gtx, it)
	}

	macro := op.Record(gtx.Ops)
	dims := panel.itemRow(app, gtx, it)
	call := macro.Stop()
	height := int(float32(dims.Size.Y) * shown)
	defer clip.Rect{Max: image.Pt(dims.Size.X, height)}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	call.Add(gtx.Ops)
	return Dimensions{Size: image.Pt(dims.Size.X, height)}
}

func chevron(gtx Context, openness float32, fg color.NRGBA) Dimensions {
	size := float32(gtx.Dp(16))
	center := f32.Pt(size/2, size/2)
	defer op.Affine(f32.Affine2D{}.Rotate(center, openness*math.Pi/2)).Push(gtx.Ops).Pop()
	return icons.ChevronRight.Layout(gtx, 16, fg)
}

func (panel *Panel) itemRow(app base.Host, gtx Context, it hostItem) Dimensions {
	if it.newDir {
		return panel.newFolderRow(app, gtx, it.depth)
	}

	if it.host == nil {
		return panel.groupHeader(app, gtx, it)
	}

	return panel.hostRow(app, gtx, it.host, it.depth)
}

func (panel *Panel) groupHeader(app base.Host, gtx Context, it hostItem) Dimensions {
	ui := app.Kit()
	th := app.Kit().Th

	group := panel.groups[it.folder]

	if group == nil {
		group = &groupRow{drag: widget.Draggable{Type: folderMime}}
		panel.groups[it.folder] = group
	}

	ev := group.row.Update(gtx)

	if ev.Click {
		panel.toggleFolder(it.folder)
	}

	if ev.Context {
		panel.menuFolder = it.folder
		panel.folderMenu.Width = 230
		panel.folderMenu.Open([]kit.MenuItem{
			folderMenuNewHost:   {Label: "New host here", Icon: icons.PlusOutline},
			folderMenuNewFolder: {Label: "New subfolder…", Icon: icons.NewFolderOutline},
			folderMenuRename:    {Label: "Rename…", Icon: icons.Edit},
			folderMenuSep:       kit.Separator(),
			folderMenuDelete:    {Label: "Delete folder", Icon: icons.Delete, Danger: true},
		}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
	}

	if mime, ok := group.drag.Update(gtx); ok {
		group.drag.Offer(gtx, mime, io.NopCloser(strings.NewReader(it.folder)))
	}

	panel.acceptDrop(app, gtx, &group.drop, it.folder)

	hv := ui.Hover(gtx, kit.Key(group, 9), group.row.Hovered())
	fg := kit.Lerp(th.TextMuted, th.Text, hv)
	row := func(gtx Context) Dimensions {
		return ui.Row(gtx, &group.row, kit.RowOpts{Indent: unit.Dp(it.depth * folderIndent)}, func(gtx Context) Dimensions {
			openness := kit.B2F(!panel.collapsed[it.folder])

			if shown, folding := panel.foldShown[it.folder]; folding {
				openness = shown
			}

			folder := icons.FolderOutline

			switch {
			case it.full && panel.collapsed[it.folder]:
				folder = icons.FolderFilled
			case it.full:
				folder = icons.FolderOpen
			}

			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return chevron(gtx, openness, th.TextFaint) }),
				layout.Rigid(kit.Gap(6)),
				layout.Rigid(func(gtx Context) Dimensions { return folder.Layout(gtx, 18, fg) }),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					if panel.edit.active && panel.edit.path == it.folder {
						return panel.editField(app, gtx)
					}

					return ui.Label(gtx, kit.TextStyle{Color: fg}, vault.FolderName(it.folder))
				}),
			)
		})
	}

	dims := panel.draggable(app, gtx, &group.drag, row, vault.FolderName(it.folder), icons.FolderOutline)
	panel.dropArea(app, gtx, &group.drop, dims.Size)

	if panel.menuFolder == it.folder {
		ui.Menu(gtx, &panel.folderMenu)
	}

	return dims
}

func (panel *Panel) hostRow(app base.Host, gtx Context, host *vault.Host, depth int) Dimensions {
	ui := app.Kit()
	th := app.Kit().Th

	line := panel.rows[host.ID]

	if line == nil {
		line = &kit.Row{}
		panel.rows[host.ID] = line
	}

	conn := panel.connect[host.ID]

	if conn == nil {
		conn = &widget.Clickable{}
		panel.connect[host.ID] = conn
	}

	drag := panel.drags[host.ID]

	if drag == nil {
		drag = &widget.Draggable{Type: hostMime}
		panel.drags[host.ID] = drag
	}

	if conn.Clicked(gtx) {
		app.Connect(*host)
	}

	ev := line.Update(gtx)

	if ev.Click {
		panel.selected = host.ID
	}

	if ev.DoubleClick {
		app.Connect(*host)
	}

	if ev.Context {
		panel.selected = host.ID
		panel.menuHost = *host
		panel.menu.Width = 250
		panel.menu.Open([]kit.MenuItem{
			hostMenuConnect:   {Label: "Connect", Icon: icons.Play, Shortcut: "Double-click"},
			hostMenuSplit:     {Label: "Connect in split pane", Icon: icons.SplitRight},
			hostMenuSFTP:      {Label: "Open SFTP", Icon: icons.FolderOutline},
			hostMenuSep1:      kit.Separator(),
			hostMenuEdit:      {Label: "Edit…", Icon: icons.Edit},
			hostMenuDuplicate: {Label: "Duplicate", Icon: icons.Copy},
			hostMenuMove:      {Label: "Move to folder…", Icon: icons.FolderOutline},
			hostMenuCopy:      {Label: "Copy ssh command"},
			hostMenuSep2:      kit.Separator(),
			hostMenuDelete:    {Label: "Delete", Icon: icons.Delete, Danger: true},
		}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
	}

	if mime, ok := drag.Update(gtx); ok {
		drag.Offer(gtx, mime, io.NopCloser(strings.NewReader(host.ID)))
	}

	selected := panel.selected == host.ID
	indent := unit.Dp(depth*folderIndent + 22)
	ic, tint := base.HostIcon(app.Settings(), host.OS)

	if len(panel.folders) == 0 {
		indent = 0
	}

	row := func(gtx Context) Dimensions {
		hv := ui.Hover(gtx, kit.Key(line, 9), line.Hovered())
		fg := kit.Lerp(kit.Lerp(th.TextMuted, th.Text, hv), th.Text, kit.B2F(selected))
		return ui.Row(gtx, line, kit.RowOpts{Selected: selected, Focused: true, Indent: indent}, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return ic.Layout(gtx, 16, ui.IconTint(tint, kit.Lerp(th.TextMuted, fg, hv)))
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Color: fg}, host.Title()) }),
				layout.Rigid(func(gtx Context) Dimensions {
					if !line.Hovered() && !conn.Hovered() {
						return Dimensions{}
					}

					return ui.IconButtonSized(gtx, conn, icons.Play, false, 24, 16, th.TextMuted)
				}),
			)
		})
	}

	dims := panel.draggable(app, gtx, drag, row, host.Title(), ic)

	if panel.menuHost.ID == host.ID {
		ui.Menu(gtx, &panel.menu)
		ui.Menu(gtx, &panel.moveMenu)
	}

	return dims
}

func (panel *Panel) removed(it hostItem) bool {
	switch {
	case it.newDir:
		return true
	case it.host != nil:
		for index := range panel.hosts {
			if panel.hosts[index].ID == it.host.ID {
				return false
			}
		}

		return true
	}

	return !slices.Contains(panel.folders, it.folder)
}
