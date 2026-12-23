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

func (p *Panel) handleMenus(a base.Host, gtx C) {
	if i, ok := p.menu.Chosen(); ok {
		p.hostAction(a, gtx, i)
	}

	if i, ok := p.moveMenu.Chosen(); ok && i < len(p.moveDest) {
		a.Vault().MoveHost(p.menuHost.ID, p.moveDest[i])
	}

	if i, ok := p.folderMenu.Chosen(); ok {
		p.folderAction(a, i)
	}
}

func (p *Panel) hostAction(a base.Host, gtx C, i int) {
	h := p.menuHost

	switch i {
	case hostMenuConnect:
		a.Connect(h)
	case hostMenuSplit:
		a.ConnectSplit(h)
	case hostMenuSFTP:
		a.OpenSFTP(h)
	case hostMenuEdit:
		a.OpenDocked(base.Right, NewEditor(a, h))
	case hostMenuDuplicate:
		h.ID = ""
		h.Label += " (copy)"
		a.Vault().SaveHost(h)
	case hostMenuMove:
		p.openMoveMenu(gtx, h)
	case hostMenuCopy:
		cmd := "ssh " + h.Target()

		if h.Port != 22 && h.Port != 0 {
			cmd = "ssh -p " + strconv.Itoa(h.Port) + " " + strings.TrimSuffix(h.Target(), ":"+strconv.Itoa(h.Port))
		}

		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(cmd))})
		a.Toasts().Info("Copied", cmd)
	case hostMenuDelete:
		a.Open(dialogs.NewConfirm(a.Kit(), "Delete this host?", "“"+h.Title()+"” and its port forwarding rules will be removed.", "Delete", func() {
			a.Vault().DeleteHost(h.ID)
		}))
	}
}

func (p *Panel) openMoveMenu(gtx C, h vault.Host) {
	current := vault.CleanFolder(h.Group)
	p.moveDest = append(p.moveDest[:0], "")
	items := []kit.MenuItem{{Label: "No folder", Icon: icons.HomeOutline, Disabled: current == ""}}

	for _, f := range p.folders {
		p.moveDest = append(p.moveDest, f)
		items = append(items, kit.MenuItem{Label: vault.FolderName(f), Icon: icons.FolderOutline, Disabled: f == current, Depth: strings.Count(f, vault.FolderSep)})
	}

	p.moveMenu.Width = 240
	p.moveMenu.Open(items, image.Pt(gtx.Dp(24), gtx.Dp(30)))
}

func (p *Panel) folderAction(a base.Host, i int) {
	path := p.menuFolder

	switch i {
	case folderMenuNewHost:
		h := Defaults()
		h.Group = path
		a.OpenDocked(base.Right, NewEditor(a, h))
	case folderMenuNewFolder:
		p.newFolder(a, path)
	case folderMenuRename:
		p.renameFolder(a, path)
	case folderMenuDelete:
		dest := "the root"

		if parent := vault.FolderParent(path); parent != "" {
			dest = "“" + vault.FolderName(parent) + "”"
		}

		msg := "“" + vault.FolderName(path) + "” and its subfolders will be removed. Their hosts move to " + dest + "."
		a.Open(dialogs.NewConfirm(a.Kit(), "Delete this folder?", msg, "Delete", func() {
			a.Vault().DeleteFolder(path)
		}))
	}
}
