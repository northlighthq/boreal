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
	h     base.Host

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

func (p *Panel) startRename(a base.Host, key vault.Key) {
	p.renaming = key.ID
	p.rename.Start(a.Kit(), key.Label)
}

func (p *Panel) commitRename(a base.Host, key vault.Key) {
	p.renaming = ""

	if name := strings.TrimSpace(p.rename.Text()); name != "" && name != key.Label {
		key.Label = name
		a.Vault().SaveKey(key)
	}
}

func (p *Panel) Title() string     { return "Keychain" }
func (p *Panel) Icon() *icons.Icon { return icons.KeyOutline }
func (p *Panel) Side() base.Side   { return base.Right }
func (p *Panel) Shortcut() string  { return "Alt+2" }

func (p *Panel) Refresh() {
	a := p.h
	p.keys = a.Vault().Snapshot().Keys
}

func (p *Panel) Actions(gtx C) D {
	a := p.h
	k := a.Kit()
	th := a.Kit().Th

	if p.generate.Clicked(gtx) {
		a.OpenIn(p, NewGenerateKey(a))
	}

	if p.imp.Clicked(gtx) {
		go importKey(a)
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return k.IconButtonSized(gtx, &p.generate, icons.Add, false, 26, 18, th.TextMuted) }),
		layout.Rigid(func(gtx C) D { return k.IconButtonSized(gtx, &p.imp, icons.Download, false, 26, 18, th.TextMuted) }),
	)
}

func (p *Panel) Body(gtx C) D {
	defer p.enter.Ready()

	a := p.h
	k := a.Kit()
	th := a.Kit().Th

	if p.rows == nil {
		p.rows = map[string]*kit.Row{}
	}

	p.handleMenu(a, gtx)

	if len(p.keys) == 0 {
		if p.emptyGen.Clicked(gtx) {
			a.OpenIn(p, NewGenerateKey(a))
		}

		if p.emptyImp.Clicked(gtx) {
			go importKey(a)
		}

		return a.Kit().EmptyState(gtx, icons.Key, "Keychain is empty",
			"Generate an Ed25519, ECDSA or RSA key or import an existing one. Keys are encrypted with your "+vault.OSOwner+".",
			func(gtx C) D { return k.Button(gtx, &p.emptyGen, kit.Secondary, icons.Add, "Generate key") },
			func(gtx C) D { return k.Button(gtx, &p.emptyImp, kit.Secondary, icons.Download, "Import…") },
		)
	}

	shown := kit.Track(&p.enter, p.keys, func(key vault.Key) string { return key.ID })
	dims := k.List(gtx, &p.list, len(shown), func(gtx C, i int) D {
		return p.enter.Layout(gtx, shown[i].ID, func(gtx C) D {
			key := shown[i]
			r := p.rows[key.ID]

			if r == nil {
				r = &kit.Row{}
				p.rows[key.ID] = r
			}

			ev := r.Update(gtx)

			if ev.Click {
				p.selected = key.ID
				a.OpenDocked(base.Right, NewKeyDetail(a, key))
			}

			if ev.DoubleClick {
				p.startRename(a, key)
			}

			if p.copyBtn == nil {
				p.copyBtn, p.edit = map[string]*widget.Clickable{}, map[string]*widget.Clickable{}
			}

			cp, ed := p.copyBtn[key.ID], p.edit[key.ID]

			if cp == nil {
				cp, ed = &widget.Clickable{}, &widget.Clickable{}
				p.copyBtn[key.ID], p.edit[key.ID] = cp, ed
			}

			if cp.Clicked(gtx) {
				p.copyPublic(a, gtx, key)
			}

			if ed.Clicked(gtx) {
				p.startRename(a, key)
			}

			if ev.Context {
				p.selected = key.ID
				p.menuKey = key
				p.menu.Open([]kit.MenuItem{
					keyMenuCopy:   {Label: "Copy public key", Icon: icons.Copy},
					keyMenuRename: {Label: "Rename…", Icon: icons.Edit},
					keyMenuCert:   certItem(key),
					keyMenuSep:    kit.Separator(),
					keyMenuDelete: {Label: "Delete", Icon: icons.Delete, Danger: true},
				}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
			}

			return k.Row(gtx, r, kit.RowOpts{Selected: p.selected == key.ID, Focused: true, Height: 62}, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return icons.Key.Layout(gtx, 18, th.TextMuted) }),
					layout.Rigid(kit.Gap(10)),
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								if p.renaming == key.ID {
									dims, res := p.rename.Layout(gtx, a.Kit(), "Key name")

									switch res {
									case kit.EditCommit:
										p.commitRename(a, key)
									case kit.EditCancel:
										p.renaming = ""
									}

									return dims
								}

								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx C) D {
										gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(78), 0)
										return k.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, key.Label)
									}),
									layout.Rigid(kit.Gap(6)),
									layout.Rigid(func(gtx C) D {
										return k.Badge(gtx, strings.ToUpper(strings.TrimPrefix(key.Type, "ssh-")), th.TextMuted)
									}),
									layout.Rigid(func(gtx C) D {
										if key.Certificate == "" {
											return D{}
										}

										return layout.Inset{Left: 6}.Layout(gtx, func(gtx C) D { return k.Badge(gtx, "CERT", th.TextMuted) })
									}),
								)
							}),
							layout.Rigid(kit.Gap(4)),
							layout.Rigid(func(gtx C) D {
								return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextFaint, Mono: true}, sshx.Fingerprint(key.Public))
							}),
						)
					}),
					layout.Rigid(func(gtx C) D {
						if p.renaming == key.ID || !(r.Hovered() || cp.Hovered() || ed.Hovered()) {
							return D{}
						}

						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return k.IconButtonSized(gtx, ed, icons.Edit, false, 26, 15, th.TextMuted) }),
							layout.Rigid(func(gtx C) D { return k.IconButtonSized(gtx, cp, icons.Copy, false, 26, 15, th.TextMuted) }),
						)
					}),
				)
			})
		})
	})

	k.Menu(gtx, &p.menu)
	return dims
}

func (p *Panel) copyPublic(a base.Host, gtx C, key vault.Key) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(key.Public))})
	a.Toasts().Info("Public key copied", "Paste it into ~/.ssh/authorized_keys on the server.")
}

func (p *Panel) handleMenu(a base.Host, gtx C) {
	i, ok := p.menu.Chosen()

	if !ok {
		return
	}

	key := p.menuKey

	switch i {
	case keyMenuCopy:
		p.copyPublic(a, gtx, key)
	case keyMenuRename:
		p.startRename(a, key)
	case keyMenuCert:
		if key.Certificate != "" {
			key.Certificate = ""
			a.Vault().SaveKey(key)
			a.Toasts().Info("Certificate removed", key.Label)
			return
		}

		go attachCertificate(a, key)
	case keyMenuDelete:
		a.Open(dialogs.NewConfirm(a.Kit(), "Delete this key?", "“"+key.Label+"” will be removed from the vault. Hosts that use it will sign in with the agent instead.", "Delete", func() {
			a.Vault().DeleteKey(key.ID)
		}))
	}
}

func New(h base.Host) *Panel {
	return &Panel{h: h}
}

type (
	C = base.C
	D = base.D
)

func (p *Panel) MenuOpen() bool {
	return p.menu.IsOpen()
}

func (p *Panel) Renaming() string {
	return p.renaming
}

func (p *Panel) RenameEditor() *widget.Editor {
	return p.rename.Editor()
}

func certItem(key vault.Key) kit.MenuItem {
	if key.Certificate != "" {
		return kit.MenuItem{Label: "Remove certificate", Icon: icons.Shield}
	}

	return kit.MenuItem{Label: "Attach certificate…", Icon: icons.Shield}
}
