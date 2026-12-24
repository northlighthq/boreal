package hosts

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

type folderEdit struct {
	active bool
	parent string
	path   string
	field  kit.InlineEdit
}

func (panel *Panel) newFolder(app base.Host, parent string) {
	panel.startEdit(app, parent, "", "")
	panel.collapsed[parent] = false
	panel.gen++
}

func (panel *Panel) renameFolder(app base.Host, path string) {
	panel.startEdit(app, vault.FolderParent(path), path, vault.FolderName(path))
}

func (panel *Panel) startEdit(app base.Host, parent, path, name string) {
	app.CloseDocked(base.Left)
	app.ShowTool(panel)

	panel.edit = folderEdit{active: true, parent: parent, path: path}
	panel.edit.field.Start(app.Kit(), name)
}

func (panel *Panel) commitEdit(app base.Host) {
	folderEdit := &panel.edit
	name := vault.CleanFolder(folderEdit.field.Text())
	folderEdit.active = false

	if name == "" || strings.Contains(name, vault.FolderSep) && folderEdit.path != "" {
		return
	}

	to := name

	if folderEdit.parent != "" {
		to = folderEdit.parent + vault.FolderSep + name
	}

	if to != folderEdit.path && slices.Contains(panel.folders, to) {
		if folderEdit.field.Blurred() {
			return
		}

		app.Toasts().Error("Folder already exists", "A folder named “"+vault.FolderName(to)+"” already exists here.")
		folderEdit.active = true
		folderEdit.field.Start(app.Kit(), folderEdit.field.Text())
		return
	}

	if folderEdit.path == "" {
		app.Vault().CreateFolder(to)
		return
	}

	if to != folderEdit.path {
		app.Vault().RenameFolder(folderEdit.path, to)
	}
}

func (panel *Panel) editField(app base.Host, gtx Context) Dimensions {
	dims, res := panel.edit.field.Layout(gtx, app.Kit(), "Folder name")

	switch res {
	case kit.EditCommit:
		panel.commitEdit(app)
	case kit.EditCancel:
		panel.edit.active = false
	}

	return dims
}

func (panel *Panel) newFolderRow(app base.Host, gtx Context, depth int) Dimensions {
	th := app.Kit().Th
	height := gtx.Dp(app.Kit().Th.RowHeight)
	return layout.Inset{Left: unit.Dp(depth*folderIndent + 12 + 22), Right: 12}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.Y = height
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return icons.FolderOutline.Layout(gtx, 18, th.Text) }),
			layout.Rigid(kit.Gap(8)),
			layout.Flexed(1, func(gtx Context) Dimensions { return panel.editField(app, gtx) }),
		)
	})
}
