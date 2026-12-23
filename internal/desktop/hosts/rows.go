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

func (p *Panel) item(a base.Host, gtx C, it hostItem) D {
	if it.fold != "" {
		p.enter.Skip(it.key())
	}

	return p.enter.Layout(gtx, it.key(), func(gtx C) D { return p.foldedItem(a, gtx, it) })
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

func (p *Panel) foldedItem(a base.Host, gtx C, it hostItem) D {
	shown, folding := p.foldShown[it.fold]

	if !folding || shown >= 1 {
		return p.itemRow(a, gtx, it)
	}

	macro := op.Record(gtx.Ops)
	dims := p.itemRow(a, gtx, it)
	call := macro.Stop()
	height := int(float32(dims.Size.Y) * shown)
	defer clip.Rect{Max: image.Pt(dims.Size.X, height)}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	call.Add(gtx.Ops)
	return D{Size: image.Pt(dims.Size.X, height)}
}

func chevron(gtx C, openness float32, fg color.NRGBA) D {
	size := float32(gtx.Dp(16))
	center := f32.Pt(size/2, size/2)
	defer op.Affine(f32.Affine2D{}.Rotate(center, openness*math.Pi/2)).Push(gtx.Ops).Pop()
	return icons.ChevronRight.Layout(gtx, 16, fg)
}

func (p *Panel) itemRow(a base.Host, gtx C, it hostItem) D {
	if it.newDir {
		return p.newFolderRow(a, gtx, it.depth)
	}

	if it.host == nil {
		return p.groupHeader(a, gtx, it)
	}

	return p.hostRow(a, gtx, it.host, it.depth)
}

func (p *Panel) groupHeader(a base.Host, gtx C, it hostItem) D {
	k := a.Kit()
	th := a.Kit().Th

	g := p.groups[it.folder]

	if g == nil {
		g = &groupRow{drag: widget.Draggable{Type: folderMime}}
		p.groups[it.folder] = g
	}

	ev := g.row.Update(gtx)

	if ev.Click {
		p.toggleFolder(it.folder)
	}

	if ev.Context {
		p.menuFolder = it.folder
		p.folderMenu.Width = 230
		p.folderMenu.Open([]kit.MenuItem{
			folderMenuNewHost:   {Label: "New host here", Icon: icons.PlusOutline},
			folderMenuNewFolder: {Label: "New subfolder…", Icon: icons.NewFolderOutline},
			folderMenuRename:    {Label: "Rename…", Icon: icons.Edit},
			folderMenuSep:       kit.Separator(),
			folderMenuDelete:    {Label: "Delete folder", Icon: icons.Delete, Danger: true},
		}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
	}

	if mime, ok := g.drag.Update(gtx); ok {
		g.drag.Offer(gtx, mime, io.NopCloser(strings.NewReader(it.folder)))
	}

	p.acceptDrop(a, gtx, &g.drop, it.folder)

	hv := k.Hover(gtx, kit.Key(g, 9), g.row.Hovered())
	fg := kit.Lerp(th.TextMuted, th.Text, hv)
	row := func(gtx C) D {
		return k.Row(gtx, &g.row, kit.RowOpts{Indent: unit.Dp(it.depth * folderIndent)}, func(gtx C) D {
			openness := kit.B2F(!p.collapsed[it.folder])

			if shown, folding := p.foldShown[it.folder]; folding {
				openness = shown
			}

			folder := icons.FolderOutline

			switch {
			case it.full && p.collapsed[it.folder]:
				folder = icons.FolderFilled
			case it.full:
				folder = icons.FolderOpen
			}

			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return chevron(gtx, openness, th.TextFaint) }),
				layout.Rigid(kit.Gap(6)),
				layout.Rigid(func(gtx C) D { return folder.Layout(gtx, 18, fg) }),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx C) D {
					if p.edit.active && p.edit.path == it.folder {
						return p.editField(a, gtx)
					}

					return k.Label(gtx, kit.TextStyle{Color: fg}, vault.FolderName(it.folder))
				}),
			)
		})
	}

	dims := p.draggable(a, gtx, &g.drag, row, vault.FolderName(it.folder), icons.FolderOutline)
	p.dropArea(a, gtx, &g.drop, dims.Size)

	if p.menuFolder == it.folder {
		k.Menu(gtx, &p.folderMenu)
	}

	return dims
}

func (p *Panel) hostRow(a base.Host, gtx C, h *vault.Host, depth int) D {
	k := a.Kit()
	th := a.Kit().Th

	r := p.rows[h.ID]

	if r == nil {
		r = &kit.Row{}
		p.rows[h.ID] = r
	}

	conn := p.connect[h.ID]

	if conn == nil {
		conn = &widget.Clickable{}
		p.connect[h.ID] = conn
	}

	drag := p.drags[h.ID]

	if drag == nil {
		drag = &widget.Draggable{Type: hostMime}
		p.drags[h.ID] = drag
	}

	if conn.Clicked(gtx) {
		a.Connect(*h)
	}

	ev := r.Update(gtx)

	if ev.Click {
		p.selected = h.ID
	}

	if ev.DoubleClick {
		a.Connect(*h)
	}

	if ev.Context {
		p.selected = h.ID
		p.menuHost = *h
		p.menu.Width = 250
		p.menu.Open([]kit.MenuItem{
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
		drag.Offer(gtx, mime, io.NopCloser(strings.NewReader(h.ID)))
	}

	selected := p.selected == h.ID
	indent := unit.Dp(depth*folderIndent + 22)
	ic, tint := base.HostIcon(a.Settings(), h.OS)

	if len(p.folders) == 0 {
		indent = 0
	}

	row := func(gtx C) D {
		hv := k.Hover(gtx, kit.Key(r, 9), r.Hovered())
		fg := kit.Lerp(kit.Lerp(th.TextMuted, th.Text, hv), th.Text, kit.B2F(selected))
		return k.Row(gtx, r, kit.RowOpts{Selected: selected, Focused: true, Indent: indent}, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return ic.Layout(gtx, 16, k.IconTint(tint, kit.Lerp(th.TextMuted, fg, hv))) }),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx C) D { return k.Label(gtx, kit.TextStyle{Color: fg}, h.Title()) }),
				layout.Rigid(func(gtx C) D {
					if !r.Hovered() && !conn.Hovered() {
						return D{}
					}

					return k.IconButtonSized(gtx, conn, icons.Play, false, 24, 16, th.TextMuted)
				}),
			)
		})
	}

	dims := p.draggable(a, gtx, drag, row, h.Title(), ic)

	if p.menuHost.ID == h.ID {
		k.Menu(gtx, &p.menu)
		k.Menu(gtx, &p.moveMenu)
	}

	return dims
}

func (p *Panel) removed(it hostItem) bool {
	switch {
	case it.newDir:
		return true
	case it.host != nil:
		for i := range p.hosts {
			if p.hosts[i].ID == it.host.ID {
				return false
			}
		}

		return true
	}

	return !slices.Contains(p.folders, it.folder)
}
