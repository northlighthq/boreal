package keychain

import (
	"image"
	"io"
	"strings"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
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
	enter kit.Entrance
	app   base.Host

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
	defer panel.enter.Ready()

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

	shown := kit.Track(&panel.enter, panel.keys, func(key vault.Key) string { return key.ID })
	dims := ui.List(gtx, &panel.list, len(shown), func(gtx Context, index int) Dimensions {
		return panel.enter.Layout(gtx, shown[index].ID, func(gtx Context) Dimensions {
			key := shown[index]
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
