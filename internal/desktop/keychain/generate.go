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
