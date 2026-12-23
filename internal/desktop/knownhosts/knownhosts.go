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
	h     base.Host

	list   kit.ScrollList
	menu   kit.Menu
	rows   map[string]*kit.Row
	known  []vault.KnownHost
	pick   vault.KnownHost
	forget map[string]*widget.Clickable
}

func (p *Panel) Title() string     { return "Known Hosts" }
func (p *Panel) Icon() *icons.Icon { return icons.ShieldOutline }
func (p *Panel) Side() base.Side   { return base.Right }
func (p *Panel) Shortcut() string  { return "Alt+5" }

func (p *Panel) Refresh() {
	a := p.h
	p.known = a.Vault().Snapshot().KnownHosts
}

func (p *Panel) Actions(gtx C) D {
	return D{}
}

func (p *Panel) Body(gtx C) D {
	defer p.enter.Ready()

	a := p.h
	k := a.Kit()
	th := a.Kit().Th

	if p.rows == nil {
		p.rows = map[string]*kit.Row{}
	}

	if i, ok := p.menu.Chosen(); ok && i == 0 {
		host := p.pick.Host
		a.Open(dialogs.NewConfirm(a.Kit(), "Forget this host?", "You'll be asked to confirm again the next time you connect to "+host+".", "Forget", func() {
			a.Vault().ForgetHost(host)
		}))
	}

	if len(p.known) == 0 {
		return a.Kit().EmptyState(gtx, icons.Fingerprint, "No verified servers",
			"Servers show up here once you accept their fingerprint.")
	}

	shown := kit.Track(&p.enter, p.known, func(known vault.KnownHost) string { return known.Host })
	dims := k.List(gtx, &p.list, len(shown), func(gtx C, i int) D {
		return p.enter.Layout(gtx, shown[i].Host, func(gtx C) D {
			kh := shown[i]
			r := p.rows[kh.Host]

			if r == nil {
				r = &kit.Row{}
				p.rows[kh.Host] = r
			}

			if ev := r.Update(gtx); ev.Context {
				p.pick = kh
				p.menu.Open([]kit.MenuItem{{Label: "Forget", Icon: icons.Delete, Danger: true}}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
			}

			if p.forget == nil {
				p.forget = map[string]*widget.Clickable{}
			}

			fg := p.forget[kh.Host]

			if fg == nil {
				fg = &widget.Clickable{}
				p.forget[kh.Host] = fg
			}

			if fg.Clicked(gtx) {
				host := kh.Host
				a.Open(dialogs.NewConfirm(a.Kit(), "Forget this host?", "You'll be asked to confirm again the next time you connect to "+host+".", "Forget", func() {
					a.Vault().ForgetHost(host)
				}))
			}

			return k.Row(gtx, r, kit.RowOpts{Height: 62}, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return icons.Shield.Layout(gtx, 18, th.TextMuted) }),
					layout.Rigid(kit.Gap(10)),
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx C) D { return hostLabel(k, gtx, kh.Host) }),
									layout.Rigid(func(gtx C) D {
										return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D { return k.Badge(gtx, keyTypeLabel(kh.KeyType), th.TextMuted) })
									}),
								)
							}),
							layout.Rigid(kit.Gap(4)),
							layout.Rigid(func(gtx C) D {
								return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextFaint, Mono: true, MaxLines: 1}, kh.Fingerprint)
							}),
						)
					}),
					layout.Rigid(func(gtx C) D {
						if !(r.Hovered() || fg.Hovered()) {
							return D{}
						}

						return k.IconButtonSized(gtx, fg, icons.Delete, false, 26, 15, th.TextMuted)
					}),
				)
			})
		})
	})

	k.Menu(gtx, &p.menu)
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

func hostLabel(k *kit.Kit, gtx C, address string) D {
	th := k.Th
	name, port := splitPort(address)
	suffix := ""

	if port != "" {
		suffix = ":" + port
	}

	reserve := gtx.Dp(portReserve) * len([]rune(suffix)) / portReserveChars

	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X = 0
			gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-reserve, 0)
			return k.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, name)
		}),
		layout.Rigid(func(gtx C) D {
			if suffix == "" {
				return D{}
			}

			return k.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 1}, suffix)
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

func New(h base.Host) *Panel {
	return &Panel{h: h}
}

type (
	C = base.C
	D = base.D
)
