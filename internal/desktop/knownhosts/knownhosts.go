package knownhosts

import (
	"image"
	"net"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

type Panel struct {
	enter kit.Entrance
	app   base.Host

	list   kit.ScrollList
	menu   kit.Menu
	rows   map[string]*kit.Row
	known  []vault.KnownHost
	pick   vault.KnownHost
	forget map[string]*widget.Clickable
}

func (panel *Panel) Title() string     { return "Known Hosts" }
func (panel *Panel) Icon() *icons.Icon { return icons.ShieldOutline }
func (panel *Panel) Side() base.Side   { return base.Right }
func (panel *Panel) Shortcut() string  { return "Alt+5" }

func (panel *Panel) Refresh() {
	app := panel.app
	panel.known = app.Vault().Snapshot().KnownHosts
}

func (panel *Panel) Actions(gtx Context) Dimensions {
	return Dimensions{}
}

func (panel *Panel) Body(gtx Context) Dimensions {
	defer panel.enter.Ready()

	app := panel.app
	ui := app.Kit()
	th := app.Kit().Th

	if panel.rows == nil {
		panel.rows = map[string]*kit.Row{}
	}

	if index, ok := panel.menu.Chosen(); ok && index == 0 {
		host := panel.pick.Host
		app.Open(dialogs.NewConfirm(app.Kit(), "Forget this host?", "You'll be asked to confirm again the next time you connect to "+host+".", "Forget", func() {
			app.Vault().ForgetHost(host)
		}))
	}

	if len(panel.known) == 0 {
		return app.Kit().EmptyState(gtx, icons.Fingerprint, "No verified servers",
			"Servers show up here once you accept their fingerprint.")
	}

	shown := kit.Track(&panel.enter, panel.known, func(known vault.KnownHost) string { return known.Host })
	dims := ui.List(gtx, &panel.list, len(shown), func(gtx Context, index int) Dimensions {
		return panel.enter.Layout(gtx, shown[index].Host, func(gtx Context) Dimensions {
			kh := shown[index]
			row := panel.rows[kh.Host]

			if row == nil {
				row = &kit.Row{}
				panel.rows[kh.Host] = row
			}

			if ev := row.Update(gtx); ev.Context {
				panel.pick = kh
				panel.menu.Open([]kit.MenuItem{{Label: "Forget", Icon: icons.Delete, Danger: true}}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
			}

			if panel.forget == nil {
				panel.forget = map[string]*widget.Clickable{}
			}

			fg := panel.forget[kh.Host]

			if fg == nil {
				fg = &widget.Clickable{}
				panel.forget[kh.Host] = fg
			}

			if fg.Clicked(gtx) {
				host := kh.Host
				app.Open(dialogs.NewConfirm(app.Kit(), "Forget this host?", "You'll be asked to confirm again the next time you connect to "+host+".", "Forget", func() {
					app.Vault().ForgetHost(host)
				}))
			}

			return ui.Row(gtx, row, kit.RowOpts{Height: 62}, func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions { return icons.Shield.Layout(gtx, 18, th.TextMuted) }),
					layout.Rigid(kit.Gap(10)),
					layout.Flexed(1, func(gtx Context) Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx Context) Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx Context) Dimensions { return hostLabel(ui, gtx, kh.Host) }),
									layout.Rigid(func(gtx Context) Dimensions {
										return layout.Inset{Left: 8}.Layout(gtx, func(gtx Context) Dimensions { return ui.Badge(gtx, keyTypeLabel(kh.KeyType), th.TextMuted) })
									}),
								)
							}),
							layout.Rigid(kit.Gap(4)),
							layout.Rigid(func(gtx Context) Dimensions {
								return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextFaint, Mono: true, MaxLines: 1}, kh.Fingerprint)
							}),
						)
					}),
					layout.Rigid(func(gtx Context) Dimensions {
						if !(row.Hovered() || fg.Hovered()) {
							return Dimensions{}
						}

						return ui.IconButtonSized(gtx, fg, icons.Delete, false, 26, 15, th.TextMuted)
					}),
				)
			})
		})
	})

	ui.Menu(gtx, &panel.menu)
	return dims
}

const defaultPort = "22"

func splitPort(address string) (string, string) {
	name, port, err := net.SplitHostPort(address)

	if err != nil || port == defaultPort {
		return strings.TrimSuffix(address, ":"+defaultPort), ""
	}

	return name, port
}

func hostLabel(ui *kit.Kit, gtx Context, address string) Dimensions {
	th := ui.Th
	name, port := splitPort(address)
	suffix := ""

	if port != "" {
		suffix = ":" + port
	}

	reserve := gtx.Dp(portReserve) * len([]rune(suffix)) / portReserveChars

	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			gtx.Constraints.Min.X = 0
			gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-reserve, 0)
			return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, name)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if suffix == "" {
				return Dimensions{}
			}

			return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 1}, suffix)
		}),
	)
}

const (
	portReserve      = 48
	portReserveChars = 5
)

func keyTypeLabel(keyType string) string {
	switch {
	case strings.Contains(keyType, "ed25519"):
		return "ED25519"
	case strings.HasPrefix(keyType, "ecdsa"):
		return "ECDSA"
	case strings.Contains(keyType, "rsa"):
		return "RSA"
	}

	return strings.ToUpper(strings.TrimPrefix(keyType, "ssh-"))
}

func New(app base.Host) *Panel {
	return &Panel{app: app}
}

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)
