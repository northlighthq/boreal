package settings

import (
	"errors"
	"fmt"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/hello"
	"github.com/northlighthq/windgate/internal/platform/jumplist"
	"github.com/northlighthq/windgate/internal/platform/open"
	"github.com/northlighthq/windgate/internal/platform/sessionlock"
)

const minMasterPassword = vault.MinPassword

var lockAfterMinutes = []int{0, 1, 5, 15, 30, 60, 120, 240}

var lockAfterLabels = []string{"Never", "After 1 minute", "After 5 minutes", "After 15 minutes", "After 30 minutes", "After 1 hour", "After 2 hours", "After 4 hours"}

type security struct {
	current, next, confirm widget.Editor
	setPassword, remove    widget.Clickable
	lockNow, forget        widget.Clickable
	osUnlock               widget.Bool
	osUnlockJob            async
	readKnown, writeKnown  widget.Bool
	lockOnSystem, hello    widget.Bool
	taskbarHosts           widget.Bool
	lockAfter              kit.Select
	message                string
	failed                 bool

	export, imp, sshConfig widget.Clickable
	openData               widget.Clickable
}

func (section *security) init(lockAfter int) {
	for _, editor := range []*widget.Editor{&section.current, &section.next, &section.confirm} {
		editor.SingleLine, editor.Mask = true, '•'
	}

	for index, minute := range lockAfterMinutes {
		if minute == lockAfter {
			section.lockAfter.Value = index
		}
	}
}

func (section *security) report(err error, ok string) {
	section.failed = err != nil
	section.message = ok

	switch {
	case errors.Is(err, vault.ErrWrongPassword):
		section.message = "The current password is wrong."
	case err != nil:
		section.message = err.Error()
	}
}

func (section *security) update(app base.Host, gtx Context) {
	store := app.Vault()

	if err, ok := section.osUnlockJob.poll(); ok {
		section.report(err, "")
	}

	if section.osUnlock.Update(gtx) && !section.osUnlockJob.busy() {
		on := section.osUnlock.Value
		section.osUnlockJob.run(app, func() error { return store.SetOSUnlock(on) })
	}

	if !section.osUnlockJob.busy() {
		section.osUnlock.Value = store.OSUnlock()
	}

	if section.setPassword.Clicked(gtx) {
		switch next := section.next.Text(); {
		case len([]rune(next)) < minMasterPassword:
			section.report(fmt.Errorf("the master password must be at least %d characters long", minMasterPassword), "")
		case next != section.confirm.Text():
			section.report(errors.New("the new passwords don't match"), "")
		default:
			section.report(store.SetPassword(section.current.Text(), next), "Master password saved.")
		}

		if !section.failed {
			section.current.SetText("")
			section.next.SetText("")
			section.confirm.SetText("")
		}
	}

	if section.remove.Clicked(gtx) {
		section.report(store.SetPassword(section.current.Text(), ""), "Master password removed. The vault opens with your "+vault.OSOwner+".")

		if !section.failed {
			section.current.SetText("")
		}
	}

	if section.forget.Clicked(gtx) {
		section.report(store.ForgetPassphrases(), "Saved passphrases forgotten. Windgate will ask for them when connecting.")
	}

	if section.lockNow.Clicked(gtx) {
		app.LockVault()
	}

	if section.export.Clicked(gtx) {
		app.ExportData()
	}

	if section.imp.Clicked(gtx) {
		app.ImportData()
	}

	if section.sshConfig.Clicked(gtx) {
		app.ExportSSHConfig()
	}

	if section.openData.Clicked(gtx) {
		openDataFolder(app)
	}
}

func openDataFolder(app base.Host) {
	dir, err := config.Dir()

	if err == nil {
		err = open.File(dir)
	}

	if err != nil {
		app.Toasts().Error("Couldn't open the data folder", err.Error())
	}
}

func (dialog *Dialog) securityPage(app base.Host, page page) []layout.FlexChild {
	ui := page.ui
	th := ui.Th
	section := &dialog.sec
	store := app.Vault()
	has := store.HasPassword()
	helloRow := app.HelloAvailable() && store.OSUnlock()
	canLock := has || helloRow && section.hello.Value

	var lock []layout.Widget

	if helloRow {
		helloText := "Ask for " + hello.Name + " to unlock Windgate after it locks."

		if !has {
			helloText += " It locks the window, but programs running as you could still read the vault: set a master password below for that."
		}

		lock = append(lock, page.item(hello.Name, helloText, page.toggle(&section.hello)))
	}

	switch {
	case canLock:
		lock = append(lock, page.item("Lock automatically", "After this long without using Windgate.", page.choose(&section.lockAfter, lockAfterLabels)))

		if sessionlock.Supported {
			lock = append(lock, page.item("Lock with "+vault.System, "Also lock when "+vault.System+" locks the session.", page.toggle(&section.lockOnSystem)))
		}

		lock = append(lock, page.item("Lock now", keys.Label("Ctrl+Shift+L"), func(gtx Context) Dimensions {
			return ui.Button(gtx, &section.lockNow, kit.Secondary, icons.Lock, "Lock")
		}))
	case helloRow:
		lock = append(lock, page.note("Windgate stays unlocked. Turn on "+hello.Name+" or set a master password to lock it.", th.TextMuted))
	default:
		lock = append(lock, page.note("Windgate stays unlocked. Set a master password to lock it.", th.TextMuted))
	}

	status := "Not set. The vault opens with your " + vault.OSOwner + " only."

	if has {
		status = "Set. Windgate asks for it when it opens."
	}

	vaultRows := []layout.Widget{
		page.item("Storage", "Encrypted with XChaCha20-Poly1305. "+vaultSummary(app)+" The folder is in Data.", nil),
		page.item("Master password", status, nil),
	}

	if has {
		vaultRows = append(vaultRows, page.item("Unlock with "+vault.OSName, "Open the vault on this "+vault.Device+" without typing the password.", page.toggle(&section.osUnlock)))
	}

	title, label := "Set a master password", "Set password"

	if has {
		title, label = "Change the master password", "Change password"
	}

	pass := func(ed *widget.Editor, hint string) layout.Widget {
		return page.width(wideField, func(gtx Context) Dimensions { return ui.Field(gtx, ed, kit.FieldOpts{Icon: icons.Lock, Hint: hint}) })
	}

	var change []layout.Widget

	if has {
		change = append(change, page.item("Current password", "", pass(&section.current, "Current master password")))
	}

	change = append(change,
		page.item("New password", fmt.Sprintf("At least %d characters.", minMasterPassword), pass(&section.next, "New password")),
		page.item("Repeat it", "", pass(&section.confirm, "New password again")),
		page.block(func(gtx Context) Dimensions {
			buttons := []layout.FlexChild{
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Button(gtx, &section.setPassword, kit.Secondary, icons.Key, label)
				}),
			}

			if has {
				buttons = append(buttons,
					layout.Rigid(kit.Gap(8)),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Button(gtx, &section.remove, kit.Danger, nil, "Remove password")
					}),
				)
			}

			if section.message != "" {
				tint := th.TextMuted

				if section.failed {
					tint = th.Danger
				}

				buttons = append(buttons,
					layout.Rigid(kit.Gap(14)),
					layout.Flexed(1, func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: tint, MaxLines: 2}, section.message)
					}),
				)
			}

			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, buttons...)
		}),
	)

	children := []layout.FlexChild{
		page.header(settingsPages[pageSecurity].title),
		page.group("Lock", lock...),
		page.group("Vault", vaultRows...),
		page.group(title, change...),
	}

	if jumplist.Supported {
		children = append(children, page.group("Taskbar",
			page.item("Recent hosts", "List them when you right-click Windgate in the taskbar. Windows stores their names unencrypted, so they're cleared when Windgate locks, or when it closes if the vault needs its master password.", page.toggle(&section.taskbarHosts)),
		))
	}

	if count := store.SavedPassphrases(); count > 0 {
		children = append(children, page.group("Key passphrases",
			page.item(fmt.Sprintf("%d keys keep their passphrase in the vault", count), "Forget them to be asked each time you connect.", func(gtx Context) Dimensions {
				return ui.Button(gtx, &section.forget, kit.Secondary, nil, "Forget them")
			}),
		))
	}

	return children
}

func (dialog *Dialog) dataPage(app base.Host, page page) []layout.FlexChild {
	ui := page.ui
	th := ui.Th
	section := &dialog.sec
	folder, _ := config.Dir()

	action := func(clk *widget.Clickable, ic *icons.Icon, label string) layout.Widget {
		return func(gtx Context) Dimensions { return ui.Button(gtx, clk, kit.Secondary, ic, label) }
	}

	return []layout.FlexChild{
		page.header(settingsPages[pageData].title),
		layout.Rigid(func(gtx Context) Dimensions {
			return heroCard(ui, gtx, hero{
				art:      func(gtx Context) Dimensions { return dataBadge(ui, gtx) },
				title:    "Your vault",
				subtitle: vaultSummary(app) + " Encrypted with XChaCha20-Poly1305.",
				pill:     folder,
				action: func(gtx Context) Dimensions {
					return ui.Button(gtx, &section.openData, kit.Ghost, icons.FolderOpen, "Open folder")
				},
			})
		}),
		page.group("Backup",
			page.item("Export", "An encrypted .windgate file with hosts, keys, snippets and more. Passwords stay out unless you include them.", action(&section.export, icons.Upload, "Export…")),
			page.item("Import", "Merge a .windgate or .boreal file. Nothing is deleted and trusted host keys are kept.", action(&section.imp, icons.Download, "Import…")),
		),
		page.group("Other tools",
			page.item("SSH config", "Your hosts in ~/.ssh/config format, without passwords or keys.", action(&section.sshConfig, icons.File, "Export…")),
		),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 2}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, "Backups never leave this computer unless you move the file yourself.")
			})
		}),
	}
}

const dataArtSize = 40

func dataBadge(ui *kit.Kit, gtx Context) Dimensions {
	return icons.Disk.Layout(gtx, dataArtSize, ui.Th.Text)
}
