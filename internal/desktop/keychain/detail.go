package keychain

import (
	"image"
	"io"
	"strings"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

const (
	detailWidth      = 460
	detailCardPad    = unit.Dp(14)
	detailRowGap     = unit.Dp(12)
	detailGroupGap   = unit.Dp(20)
	detailLabelWidth = unit.Dp(96)
	detailKeyLines   = 8
	detailDateLayout = "2 Jan 2006, 15:04"
)

type KeyDetail struct {
	h      base.Host
	key    vault.Key
	dlg    kit.Dialog
	copy   widget.Clickable
	rename widget.Clickable
	remove widget.Clickable
	cert   widget.Clickable
}

func NewKeyDetail(h base.Host, key vault.Key) *KeyDetail {
	return &KeyDetail{h: h, key: key}
}

func (d *KeyDetail) Dialog() *kit.Dialog {
	return &d.dlg
}

func (d *KeyDetail) Layout(gtx C) bool {
	a := d.h
	k := a.Kit()

	if fresh, ok := findKey(a, d.key.ID); ok {
		d.key = fresh
	}

	if d.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(d.key.Public))})
		a.Toasts().Info("Public key copied", "Paste it into ~/.ssh/authorized_keys on the server.")
	}

	if d.cert.Clicked(gtx) {
		d.toggleCertificate(a)
	}

	if d.remove.Clicked(gtx) {
		key := d.key
		a.Open(dialogs.NewConfirm(k, "Delete this key?", "“"+key.Label+"” will be removed from the vault. Hosts that use it will sign in with the agent instead.", "Delete", func() {
			a.Vault().DeleteKey(key.ID)
		}))
	}

	return k.Dialog(gtx, &d.dlg, kit.DialogOpts{
		Title:    d.key.Label,
		Subtitle: keyKind(d.key),
		Width:    detailWidth,
		Body: func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return d.facts(k, gtx) }),
				layout.Rigid(kit.Gap(detailGroupGap)),
				layout.Rigid(func(gtx C) D { return d.publicKey(k, gtx) }),
				layout.Rigid(kit.Gap(detailGroupGap)),
				layout.Rigid(func(gtx C) D { return d.usedBy(a, k, gtx) }),
			)
		},
		Footer: kit.Buttons(
			func(gtx C) D { return k.Button(gtx, &d.remove, kit.Ghost, icons.Delete, "Delete") },
			func(gtx C) D { return k.Button(gtx, &d.copy, kit.Primary, icons.Copy, "Copy public key") },
		),
	}) || d.gone()
}

func (d *KeyDetail) gone() bool {
	_, ok := findKey(d.h, d.key.ID)
	return !ok
}

func (d *KeyDetail) toggleCertificate(a base.Host) {
	if d.key.Certificate == "" {
		go attachCertificate(a, d.key)
		return
	}

	key := d.key
	key.Certificate = ""
	a.Vault().SaveKey(key)
	a.Toasts().Info("Certificate removed", key.Label)
}

func (d *KeyDetail) facts(k *kit.Kit, gtx C) D {
	th := k.Th
	certificate := "None"
	certAction := "Attach…"

	if d.key.Certificate != "" {
		certificate, certAction = "Attached", "Remove"
	}

	created := "Unknown"

	if !d.key.Created.IsZero() {
		created = d.key.Created.Local().Format(detailDateLayout)
	}

	return detailCard(k, gtx, "Details",
		detailRow(k, "Type", func(gtx C) D { return k.Badge(gtx, keyKind(d.key), th.TextMuted) }),
		detailRow(k, "Fingerprint", func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Mono: true, MaxLines: 2}, sshx.Fingerprint(d.key.Public))
		}),
		detailRow(k, "Created", func(gtx C) D { return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall}, created) }),
		detailRow(k, "Certificate", func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D { return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall}, certificate) }),
				layout.Rigid(func(gtx C) D { return k.Button(gtx, &d.cert, kit.Ghost, nil, certAction) }),
			)
		}),
	)
}

func (d *KeyDetail) publicKey(k *kit.Kit, gtx C) D {
	th := k.Th

	return detailCard(k, gtx, "Public key", func(gtx C) D {
		return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Mono: true, MaxLines: detailKeyLines, Color: th.TextMuted}, d.key.Public)
	})
}

func (d *KeyDetail) usedBy(a base.Host, k *kit.Kit, gtx C) D {
	th := k.Th
	var rows []layout.Widget

	for _, host := range a.Vault().Snapshot().Hosts {
		if host.KeyID != d.key.ID {
			continue
		}

		name := host.Label

		if name == "" {
			name = host.Address
		}

		rows = append(rows, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return icons.LucideMonitor.Layout(gtx, 14, th.TextMuted) }),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, MaxLines: 1}, name) }),
			)
		})
	}

	if len(rows) == 0 {
		rows = append(rows, func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, "No host signs in with this key yet.")
		})
	}

	return detailCard(k, gtx, "Used by", rows...)
}

func detailCard(k *kit.Kit, gtx C, title string, rows ...layout.Widget) D {
	th := k.Th
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 2, Bottom: 8}.Layout(gtx, func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, Weight: font.Medium}, title)
			})
		}),
	}

	children = append(children, layout.Rigid(func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		macro := op.Record(gtx.Ops)
		dims := layout.UniformInset(detailCardPad).Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			items := make([]layout.FlexChild, 0, 2*len(rows))

			for i, row := range rows {
				if i > 0 {
					items = append(items, layout.Rigid(kit.Gap(detailRowGap)))
				}

				items = append(items, layout.Rigid(row))
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
		})
		call := macro.Stop()
		box := image.Rectangle{Max: dims.Size}
		radius := gtx.Dp(th.Radius)
		kit.RRect(gtx, box, radius, kit.Lerp(th.Editor, th.Text, cardLift))
		kit.Border(gtx, box, radius, 1, th.Border)
		call.Add(gtx.Ops)
		return dims
	}))

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

const cardLift = 0.04

func detailRow(k *kit.Kit, label string, value layout.Widget) layout.Widget {
	th := k.Th

	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Dp(detailLabelWidth)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, label)
			}),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.X = 0
				return value(gtx)
			}),
		)
	}
}

func keyKind(key vault.Key) string {
	return strings.ToUpper(strings.TrimPrefix(key.Type, "ssh-"))
}

func findKey(a base.Host, id string) (vault.Key, bool) {
	for _, key := range a.Vault().Snapshot().Keys {
		if key.ID == id {
			return key, true
		}
	}

	return vault.Key{}, false
}
