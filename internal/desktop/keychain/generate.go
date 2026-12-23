package keychain

import (
	"image"
	"io"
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

type GenerateKey struct {
	*dialogs.Form
	h         base.Host
	keep      widget.Bool
	kind      kit.Segmented
	ecdsaSize kit.Segmented
	rsaSize   kit.Segmented
	generated *vault.Key
	copy      widget.Clickable
	done      widget.Clickable
	dlg2      kit.Dialog
}

func NewGenerateKey(a base.Host) *GenerateKey {
	pass := dialogs.NewField("Passphrase", "Optional, protects the private key", "")
	pass.Secret = true
	pass.Generate = secure.Passphrase
	g := &GenerateKey{h: a, Form: dialogs.NewForm(a.Kit(), "New SSH key", "Generate key", dialogs.NewField("Name", "e.g. my-laptop", ""), pass)}
	g.rsaSize.Value = len(sshx.RSASizes) - 1
	g.Subtitle = "Creates a key pair, stored encrypted in your vault. Ed25519 is the best choice unless a server only accepts RSA or ECDSA."
	g.Extra = func(gtx C) D {
		k := a.Kit()
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Size: k.Th.TextSizeSmall, Color: k.Th.TextMuted, Weight: font.Medium}, "Type")
				})
			}),
			layout.Rigid(func(gtx C) D { return k.Segmented(gtx, &g.kind, sshx.KeyKindLabels) }),
			layout.Rigid(func(gtx C) D { return g.sizeChoice(gtx) }),
			layout.Rigid(kit.Gap(12)),
			layout.Rigid(func(gtx C) D { return k.Checkbox(gtx, &g.keep, "Remember the passphrase in the vault") }),
		)
	}

	g.OnOK = func(v []string) bool {
		label := strings.TrimSpace(v[0])

		if label == "" {
			label = "windgate"
		}

		key, err := sshx.GenerateKey(sshx.KeyKind(g.kind.Value), g.bits(), label, v[1])

		if err != nil {
			a.Toasts().Error("Couldn't generate the key", err.Error())
			return true
		}

		if !g.keep.Value {
			key.Passphrase = ""
		}

		saved, err := a.Vault().SaveKey(key)

		if err != nil {
			a.Toasts().Error("Couldn't save the key", err.Error())
			return true
		}

		if v[1] != "" && !g.keep.Value {
			a.RememberPassphrase(saved.ID, v[1])
		}

		g.generated = &saved
		return false
	}
	return g
}

func (g *GenerateKey) bits() int {
	switch sshx.KeyKind(g.kind.Value) {
	case sshx.KeyECDSA:
		return sshx.ECDSASizes[g.ecdsaSize.Value]
	case sshx.KeyRSA:
		return sshx.RSASizes[g.rsaSize.Value]
	}

	return 0
}

func (g *GenerateKey) sizeChoice(gtx C) D {
	k := g.h.Kit()
	choice, sizes, unit := &g.ecdsaSize, sshx.ECDSASizes, "P-"

	switch sshx.KeyKind(g.kind.Value) {
	case sshx.KeyECDSA:
	case sshx.KeyRSA:
		choice, sizes, unit = &g.rsaSize, sshx.RSASizes, ""
	default:
		return D{}
	}

	labels := make([]string, len(sizes))

	for i, size := range sizes {
		labels[i] = unit + strconv.Itoa(size)

		if unit == "" {
			labels[i] += " bits"
		}
	}

	return layout.Inset{Top: 10}.Layout(gtx, func(gtx C) D { return k.Segmented(gtx, choice, labels) })
}

func (g *GenerateKey) Layout(gtx C) bool {
	a := g.h

	if g.generated == nil {
		return g.Form.Layout(gtx)
	}

	g.dlg2.Docked = g.Form.Dialog().Docked

	k := a.Kit()

	if g.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(g.generated.Public))})
		a.Toasts().Info("Public key copied", "")
	}

	if g.done.Clicked(gtx) {
		return true
	}

	return k.Dialog(gtx, &g.dlg2, kit.DialogOpts{
		Title:    "Your key is ready",
		Subtitle: "Add this public key to ~/.ssh/authorized_keys on each server you want to reach.",
		Width:    560,
		Body:     func(gtx C) D { return keyBox(a, gtx, *g.generated) },
		Footer: kit.Buttons(
			func(gtx C) D { return k.Button(gtx, &g.copy, kit.Secondary, icons.Copy, "Copy") },
			func(gtx C) D { return k.Button(gtx, &g.done, kit.Primary, nil, "Done") },
		),
	})
}

func keyBox(a base.Host, gtx C, key vault.Key) D {
	k := a.Kit()
	th := a.Kit().Th
	gtx.Constraints.Min.X = gtx.Constraints.Max.X

	rec := op.Record(gtx.Ops)
	dims := layout.UniformInset(12).Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return icons.Key.Layout(gtx, 16, th.TextMuted) }),
					layout.Rigid(kit.Gap(8)),
					layout.Flexed(1, func(gtx C) D { return k.Label(gtx, kit.TextStyle{Weight: font.Medium}, key.Label) }),
					layout.Rigid(func(gtx C) D {
						return k.Badge(gtx, strings.ToUpper(strings.TrimPrefix(key.Type, "ssh-")), th.TextMuted)
					}),
				)
			}),
			layout.Rigid(kit.Gap(4)),
			layout.Rigid(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Mono: true}, sshx.Fingerprint(key.Public))
			}),
			layout.Rigid(kit.Gap(10)),
			layout.Rigid(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Mono: true, Size: th.TextSizeSmall, MaxLines: 8, Color: th.TextMuted}, key.Public)
			}),
		)
	})
	call := rec.Stop()
	r := image.Rectangle{Max: dims.Size}
	kit.RRect(gtx, r, gtx.Dp(th.Radius), kit.Lerp(th.Panel, th.Window, 0.6))
	kit.Border(gtx, r, gtx.Dp(th.Radius), 1, th.Border)
	call.Add(gtx.Ops)
	return dims
}
