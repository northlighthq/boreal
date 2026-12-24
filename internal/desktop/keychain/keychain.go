package keychain

import (
	"image"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/secure"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

const (
	keyMenuCopy = iota
	keyMenuRename
	keyMenuCert
	keyMenuSep
	keyMenuDelete
)

type Panel struct {
	app base.Host

	generate widget.Clickable
	imp      widget.Clickable
	emptyGen widget.Clickable
	emptyImp widget.Clickable
	list     kit.ScrollList
	menu     kit.Menu
	rows     map[string]*kit.Row
	keys     []vault.Key
	selected string
	menuKey  vault.Key

	renaming string
	rename   kit.InlineEdit
	copyBtn  map[string]*widget.Clickable
	edit     map[string]*widget.Clickable
}

func (panel *Panel) startRename(app base.Host, key vault.Key) {
	panel.renaming = key.ID
	panel.rename.Start(app.Kit(), key.Label)
}

func (panel *Panel) commitRename(app base.Host, key vault.Key) {
	panel.renaming = ""

	if name := strings.TrimSpace(panel.rename.Text()); name != "" && name != key.Label {
		key.Label = name
		app.Vault().SaveKey(key)
	}
}

func (panel *Panel) Title() string     { return "Keychain" }
func (panel *Panel) Icon() *icons.Icon { return icons.KeyOutline }
func (panel *Panel) Side() base.Side   { return base.Right }
func (panel *Panel) Shortcut() string  { return "Alt+2" }

func (panel *Panel) Refresh() {
	app := panel.app
	panel.keys = app.Vault().Snapshot().Keys
}

func (panel *Panel) Actions(gtx Context) Dimensions {
	app := panel.app
	ui := app.Kit()
	th := app.Kit().Th

	if panel.generate.Clicked(gtx) {
		app.OpenIn(panel, NewGenerateKey(app))
	}

	if panel.imp.Clicked(gtx) {
		go importKey(app)
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.IconButtonSized(gtx, &panel.generate, icons.Add, false, 26, 18, th.TextMuted)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.IconButtonSized(gtx, &panel.imp, icons.Download, false, 26, 18, th.TextMuted)
		}),
	)
}

func (panel *Panel) Body(gtx Context) Dimensions {
	app := panel.app
	ui := app.Kit()
	th := app.Kit().Th

	if panel.rows == nil {
		panel.rows = map[string]*kit.Row{}
	}

	panel.handleMenu(app, gtx)

	if len(panel.keys) == 0 {
		if panel.emptyGen.Clicked(gtx) {
			app.OpenIn(panel, NewGenerateKey(app))
		}

		if panel.emptyImp.Clicked(gtx) {
			go importKey(app)
		}

		return app.Kit().EmptyState(gtx, icons.Key, "Keychain is empty",
			"Generate an Ed25519, ECDSA or RSA key or import an existing one. Keys are encrypted with your "+vault.OSOwner+".",
			func(gtx Context) Dimensions {
				return ui.Button(gtx, &panel.emptyGen, kit.Secondary, icons.Add, "Generate key")
			},
			func(gtx Context) Dimensions {
				return ui.Button(gtx, &panel.emptyImp, kit.Secondary, icons.Download, "Import…")
			},
		)
	}

	dims := ui.List(gtx, &panel.list, len(panel.keys), func(gtx Context, index int) Dimensions {
		key := panel.keys[index]
		row := panel.rows[key.ID]

		if row == nil {
			row = &kit.Row{}
			panel.rows[key.ID] = row
		}

		ev := row.Update(gtx)

		if ev.Click {
			panel.selected = key.ID
			app.OpenDocked(base.Right, NewKeyDetail(app, key))
		}

		if ev.DoubleClick {
			panel.startRename(app, key)
		}

		if panel.copyBtn == nil {
			panel.copyBtn, panel.edit = map[string]*widget.Clickable{}, map[string]*widget.Clickable{}
		}

		cp, ed := panel.copyBtn[key.ID], panel.edit[key.ID]

		if cp == nil {
			cp, ed = &widget.Clickable{}, &widget.Clickable{}
			panel.copyBtn[key.ID], panel.edit[key.ID] = cp, ed
		}

		if cp.Clicked(gtx) {
			panel.copyPublic(app, gtx, key)
		}

		if ed.Clicked(gtx) {
			panel.startRename(app, key)
		}

		if ev.Context {
			panel.selected = key.ID
			panel.menuKey = key
			panel.menu.Open([]kit.MenuItem{
				keyMenuCopy:   {Label: "Copy public key", Icon: icons.Copy},
				keyMenuRename: {Label: "Rename…", Icon: icons.Edit},
				keyMenuCert:   certItem(key),
				keyMenuSep:    kit.Separator(),
				keyMenuDelete: {Label: "Delete", Icon: icons.Delete, Danger: true},
			}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
		}

		return ui.Row(gtx, row, kit.RowOpts{Selected: panel.selected == key.ID, Focused: true, Height: 62}, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return icons.Key.Layout(gtx, 18, th.TextMuted) }),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions {
							if panel.renaming == key.ID {
								dims, res := panel.rename.Layout(gtx, app.Kit(), "Key name")

								switch res {
								case kit.EditCommit:
									panel.commitRename(app, key)
								case kit.EditCancel:
									panel.renaming = ""
								}

								return dims
							}

							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx Context) Dimensions {
									gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(78), 0)
									return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, key.Label)
								}),
								layout.Rigid(kit.Gap(6)),
								layout.Rigid(func(gtx Context) Dimensions {
									return ui.Badge(gtx, strings.ToUpper(strings.TrimPrefix(key.Type, "ssh-")), th.TextMuted)
								}),
								layout.Rigid(func(gtx Context) Dimensions {
									if key.Certificate == "" {
										return Dimensions{}
									}

									return layout.Inset{Left: 6}.Layout(gtx, func(gtx Context) Dimensions { return ui.Badge(gtx, "CERT", th.TextMuted) })
								}),
							)
						}),
						layout.Rigid(kit.Gap(4)),
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextFaint, Mono: true}, sshx.Fingerprint(key.Public))
						}),
					)
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					if panel.renaming == key.ID || !(row.Hovered() || cp.Hovered() || ed.Hovered()) {
						return Dimensions{}
					}

					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.IconButtonSized(gtx, ed, icons.Edit, false, 26, 15, th.TextMuted)
						}),
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.IconButtonSized(gtx, cp, icons.Copy, false, 26, 15, th.TextMuted)
						}),
					)
				}),
			)
		})
	})

	ui.Menu(gtx, &panel.menu)
	return dims
}

func (panel *Panel) copyPublic(app base.Host, gtx Context, key vault.Key) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(key.Public))})
	app.Toasts().Info("Public key copied", "Paste it into ~/.ssh/authorized_keys on the server.")
}

func (panel *Panel) handleMenu(app base.Host, gtx Context) {
	index, ok := panel.menu.Chosen()

	if !ok {
		return
	}

	key := panel.menuKey

	switch index {
	case keyMenuCopy:
		panel.copyPublic(app, gtx, key)
	case keyMenuRename:
		panel.startRename(app, key)
	case keyMenuCert:
		if key.Certificate != "" {
			key.Certificate = ""
			app.Vault().SaveKey(key)
			app.Toasts().Info("Certificate removed", key.Label)
			return
		}

		go attachCertificate(app, key)
	case keyMenuDelete:
		app.Open(dialogs.NewConfirm(app.Kit(), "Delete this key?", "“"+key.Label+"” will be removed from the vault. Hosts that use it will sign in with the agent instead.", "Delete", func() {
			app.Vault().DeleteKey(key.ID)
		}))
	}
}

type GenerateKey struct {
	*dialogs.Form
	app       base.Host
	keep      widget.Bool
	kind      kit.Segmented
	ecdsaSize kit.Segmented
	rsaSize   kit.Segmented
	generated *vault.Key
	copy      widget.Clickable
	done      widget.Clickable
	dlg2      kit.Dialog
}

func NewGenerateKey(app base.Host) *GenerateKey {
	pass := dialogs.NewField("Passphrase", "Optional, protects the private key", "")
	pass.Secret = true
	pass.Generate = secure.Passphrase
	dialog := &GenerateKey{app: app, Form: dialogs.NewForm(app.Kit(), "New SSH key", "Generate key", dialogs.NewField("Name", "e.g. my-laptop", ""), pass)}
	dialog.rsaSize.Value = len(sshx.RSASizes) - 1
	dialog.Subtitle = "Creates a key pair, stored encrypted in your vault. Ed25519 is the best choice unless a server only accepts RSA or ECDSA."
	dialog.Extra = func(gtx Context) Dimensions {
		ui := app.Kit()
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextMuted, Weight: font.Medium}, "Type")
				})
			}),
			layout.Rigid(func(gtx Context) Dimensions { return ui.Segmented(gtx, &dialog.kind, sshx.KeyKindLabels) }),
			layout.Rigid(func(gtx Context) Dimensions { return dialog.sizeChoice(gtx) }),
			layout.Rigid(kit.Gap(12)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Checkbox(gtx, &dialog.keep, "Remember the passphrase in the vault")
			}),
		)
	}

	dialog.OnOK = func(values []string) bool {
		label := strings.TrimSpace(values[0])

		if label == "" {
			label = "windgate"
		}

		key, err := sshx.GenerateKey(sshx.KeyKind(dialog.kind.Value), dialog.bits(), label, values[1])

		if err != nil {
			app.Toasts().Error("Couldn't generate the key", err.Error())
			return true
		}

		if !dialog.keep.Value {
			key.Passphrase = ""
		}

		saved, err := app.Vault().SaveKey(key)

		if err != nil {
			app.Toasts().Error("Couldn't save the key", err.Error())
			return true
		}

		if values[1] != "" && !dialog.keep.Value {
			app.RememberPassphrase(saved.ID, values[1])
		}

		dialog.generated = &saved
		return false
	}
	return dialog
}

func (dialog *GenerateKey) bits() int {
	switch sshx.KeyKind(dialog.kind.Value) {
	case sshx.KeyECDSA:
		return sshx.ECDSASizes[dialog.ecdsaSize.Value]
	case sshx.KeyRSA:
		return sshx.RSASizes[dialog.rsaSize.Value]
	}

	return 0
}

func (dialog *GenerateKey) sizeChoice(gtx Context) Dimensions {
	ui := dialog.app.Kit()
	choice, sizes, unit := &dialog.ecdsaSize, sshx.ECDSASizes, "P-"

	switch sshx.KeyKind(dialog.kind.Value) {
	case sshx.KeyECDSA:
	case sshx.KeyRSA:
		choice, sizes, unit = &dialog.rsaSize, sshx.RSASizes, ""
	default:
		return Dimensions{}
	}

	labels := make([]string, len(sizes))

	for index, size := range sizes {
		labels[index] = unit + strconv.Itoa(size)

		if unit == "" {
			labels[index] += " bits"
		}
	}

	return layout.Inset{Top: 10}.Layout(gtx, func(gtx Context) Dimensions { return ui.Segmented(gtx, choice, labels) })
}

func (dialog *GenerateKey) Layout(gtx Context) bool {
	app := dialog.app

	if dialog.generated == nil {
		return dialog.Form.Layout(gtx)
	}

	dialog.dlg2.Docked = dialog.Form.Dialog().Docked

	ui := app.Kit()

	if dialog.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(dialog.generated.Public))})
		app.Toasts().Info("Public key copied", "")
	}

	if dialog.done.Clicked(gtx) {
		return true
	}

	return ui.Dialog(gtx, &dialog.dlg2, kit.DialogOpts{
		Title:    "Your key is ready",
		Subtitle: "Add this public key to ~/.ssh/authorized_keys on each server you want to reach.",
		Width:    560,
		Body:     func(gtx Context) Dimensions { return keyBox(app, gtx, *dialog.generated) },
		Footer: kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &dialog.copy, kit.Secondary, icons.Copy, "Copy") },
			func(gtx Context) Dimensions { return ui.Button(gtx, &dialog.done, kit.Primary, nil, "Done") },
		),
	})
}

func importKey(app base.Host) {
	reader, err := app.Explorer().ChooseFile()

	if err != nil {
		return
	}

	defer reader.Close()

	data, err := io.ReadAll(reader)

	if err != nil {
		app.Toasts().Error("Couldn't read the file", err.Error())
		return
	}

	label := "key"

	if named, ok := reader.(*os.File); ok {
		label = filepath.Base(named.Name())
	}

	key, err := sshx.ImportKey(label, data, "")
	pass, remember := "", false

	if sshx.IsPassphraseMissing(err) {
		msg := "The key “" + label + "” is encrypted. Enter its passphrase."

		for {
			var ok bool
			pass, remember, ok = app.AskKeyPassphrase(msg)

			if !ok {
				return
			}

			if key, err = sshx.ImportKey(label, data, pass); err == nil {
				break
			}

			msg = "That isn't the passphrase of “" + label + "”. Try again."
		}
	}

	if !remember {
		key.Passphrase = ""
	}

	if named, ok := reader.(*os.File); ok {
		if cert, err := os.ReadFile(named.Name() + "-cert.pub"); err == nil && sshx.CheckCertificate(key, string(cert)) == nil {
			key.Certificate = string(cert)
		}
	}

	if err != nil {
		app.Toasts().Error("Invalid key", err.Error())
		return
	}

	saved, err := app.Vault().SaveKey(key)

	if err != nil {
		app.Toasts().Error("Couldn't save the key", err.Error())
		return
	}

	if pass != "" && !remember {
		app.RememberPassphrase(saved.ID, pass)
	}

	app.Toasts().Success("Key imported", label)
}

func keyBox(app base.Host, gtx Context, key vault.Key) Dimensions {
	ui := app.Kit()
	th := app.Kit().Th
	gtx.Constraints.Min.X = gtx.Constraints.Max.X

	rec := op.Record(gtx.Ops)
	dims := layout.UniformInset(12).Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions { return icons.Key.Layout(gtx, 16, th.TextMuted) }),
					layout.Rigid(kit.Gap(8)),
					layout.Flexed(1, func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Weight: font.Medium}, key.Label) }),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Badge(gtx, strings.ToUpper(strings.TrimPrefix(key.Type, "ssh-")), th.TextMuted)
					}),
				)
			}),
			layout.Rigid(kit.Gap(4)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Mono: true}, sshx.Fingerprint(key.Public))
			}),
			layout.Rigid(kit.Gap(10)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Mono: true, Size: th.TextSizeSmall, MaxLines: 8, Color: th.TextMuted}, key.Public)
			}),
		)
	})
	call := rec.Stop()
	area := image.Rectangle{Max: dims.Size}
	kit.RRect(gtx, area, gtx.Dp(th.Radius), kit.Lerp(th.Panel, th.Window, 0.6))
	kit.Border(gtx, area, gtx.Dp(th.Radius), 1, th.Border)
	call.Add(gtx.Ops)
	return dims
}

func New(app base.Host) *Panel {
	return &Panel{app: app}
}

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)

func (panel *Panel) MenuOpen() bool {
	return panel.menu.IsOpen()
}

func (panel *Panel) Renaming() string {
	return panel.renaming
}

func (panel *Panel) RenameEditor() *widget.Editor {
	return panel.rename.Editor()
}

func certItem(key vault.Key) kit.MenuItem {
	if key.Certificate != "" {
		return kit.MenuItem{Label: "Remove certificate", Icon: icons.Shield}
	}

	return kit.MenuItem{Label: "Attach certificate…", Icon: icons.Shield}
}

func attachCertificate(app base.Host, key vault.Key) {
	reader, err := app.Explorer().ChooseFile(".pub")

	if err != nil {
		return
	}

	data, err := io.ReadAll(reader)
	reader.Close()

	if err != nil {
		app.Toasts().Error("Couldn't read the file", err.Error())
		return
	}

	if err := sshx.CheckCertificate(key, string(data)); err != nil {
		app.Toasts().Error("Invalid certificate", err.Error())
		return
	}

	key.Certificate = string(data)

	if _, err := app.Vault().SaveKey(key); err != nil {
		app.Toasts().Error("Couldn't save the certificate", err.Error())
		return
	}

	app.Toasts().Success("Certificate attached", key.Label)
}
