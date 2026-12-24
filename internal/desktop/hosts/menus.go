package hosts

import (
	"image"
	"io"
	"strconv"
	"strings"

	"gioui.org/io/clipboard"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

func (panel *Panel) handleMenus(app base.Host, gtx Context) {
	if index, ok := panel.menu.Chosen(); ok {
		panel.hostAction(app, gtx, index)
	}

	if index, ok := panel.moveMenu.Chosen(); ok && index < len(panel.moveDest) {
		app.Vault().MoveHost(panel.menuHost.ID, panel.moveDest[index])
	}

	if index, ok := panel.folderMenu.Chosen(); ok {
		panel.folderAction(app, index)
	}
}

func (panel *Panel) hostAction(app base.Host, gtx Context, index int) {
	host := panel.menuHost

	switch index {
	case hostMenuConnect:
		app.Connect(host)
	case hostMenuSplit:
		app.ConnectSplit(host)
	case hostMenuSFTP:
		app.OpenSFTP(host)
	case hostMenuEdit:
		app.OpenDocked(base.Right, NewEditor(app, host))
	case hostMenuDuplicate:
		host.ID = ""
		host.Label += " (copy)"
		app.Vault().SaveHost(host)
	case hostMenuMove:
		panel.openMoveMenu(gtx, host)
	case hostMenuCopy:
		cmd := "ssh " + host.Target()

		if host.Port != 22 && host.Port != 0 {
			cmd = "ssh -p " + strconv.Itoa(host.Port) + " " + strings.TrimSuffix(host.Target(), ":"+strconv.Itoa(host.Port))
		}

		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(cmd))})
		app.Toasts().Info("Copied", cmd)
	case hostMenuDelete:
		app.Open(dialogs.NewConfirm(app.Kit(), "Delete this host?", "“"+host.Title()+"” and its port forwarding rules will be removed.", "Delete", func() {
			app.Vault().DeleteHost(host.ID)
		}))
	}
}

func (panel *Panel) openMoveMenu(gtx Context, host vault.Host) {
	current := vault.CleanFolder(host.Group)
	panel.moveDest = append(panel.moveDest[:0], "")
	items := []kit.MenuItem{{Label: "No folder", Icon: icons.HomeOutline, Disabled: current == ""}}

	for _, folder := range panel.folders {
		panel.moveDest = append(panel.moveDest, folder)
		items = append(items, kit.MenuItem{Label: vault.FolderName(folder), Icon: icons.FolderOutline, Disabled: folder == current, Depth: strings.Count(folder, vault.FolderSep)})
	}

	panel.moveMenu.Width = 240
	panel.moveMenu.Open(items, image.Pt(gtx.Dp(24), gtx.Dp(30)))
}

func (panel *Panel) folderAction(app base.Host, index int) {
	path := panel.menuFolder

	switch index {
	case folderMenuNewHost:
		host := Defaults()
		host.Group = path
		app.OpenDocked(base.Right, NewEditor(app, host))
	case folderMenuNewFolder:
		panel.newFolder(app, path)
	case folderMenuRename:
		panel.renameFolder(app, path)
	case folderMenuDelete:
		dest := "the root"

		if parent := vault.FolderParent(path); parent != "" {
			dest = "“" + vault.FolderName(parent) + "”"
		}

		msg := "“" + vault.FolderName(path) + "” and its subfolders will be removed. Their hosts move to " + dest + "."
		app.Open(dialogs.NewConfirm(app.Kit(), "Delete this folder?", msg, "Delete", func() {
			app.Vault().DeleteFolder(path)
		}))
	}
}
