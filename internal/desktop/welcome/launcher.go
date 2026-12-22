package welcome

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/northlighthq/boreal/internal/common/icons"
	"github.com/northlighthq/boreal/internal/common/keys"
	"github.com/northlighthq/boreal/internal/common/kit"
	"github.com/northlighthq/boreal/internal/common/mark"
	"github.com/northlighthq/boreal/internal/core/vault"
	"github.com/northlighthq/boreal/internal/desktop/base"
)

const (
	launcherWidth     = unit.Dp(400)
	launcherRow       = unit.Dp(40)
	launcherPadding   = unit.Dp(6)
	launcherRowInset  = unit.Dp(12)
	keycapPadX        = unit.Dp(6)
	keycapHeight      = unit.Dp(20)
	launcherTitle     = "Boreal"
	launcherSubtitle  = "Connect to a server or start a local terminal."
	newHostShortcut   = "Ctrl+Shift+N"
	paletteShortcut   = "Ctrl+Shift+P"
	shortcutSeparator = "+"
)

func (w *Screen) launcher(a base.Host, gtx C, recent []vault.Host) D {
	k := a.Kit()
	th := k.Th

	return layout.Center.Layout(gtx, func(gtx C) D {
		width := min(gtx.Constraints.Max.X-gtx.Dp(48), gtx.Dp(launcherWidth))
		gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}

		children := []layout.FlexChild{
			layout.Rigid(func(gtx C) D {
				return layout.Center.Layout(gtx, func(gtx C) D { return mark.Layout(gtx, th.Name, th.LogoSize) })
			}),
			layout.Rigid(kit.Gap(20)),
			layout.Rigid(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeTitle, Weight: font.SemiBold, Align: text.Middle}, launcherTitle)
			}),
			layout.Rigid(kit.Gap(6)),
			layout.Rigid(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Color: th.TextMuted, Align: text.Middle}, launcherSubtitle)
			}),
			layout.Rigid(kit.Gap(28)),
			layout.Rigid(func(gtx C) D {
				return w.card(a, gtx,
					func(gtx C) D { return w.launcherAction(a, gtx, &w.newTerm, icons.Terminal, "New terminal", "") },
					func(gtx C) D {
						return w.launcherAction(a, gtx, &w.newHost, icons.PlusOutline, "New host", newHostShortcut)
					},
					func(gtx C) D {
						return w.launcherAction(a, gtx, &w.import_, icons.Download, "Import from ~/.ssh/config", "")
					},
					func(gtx C) D {
						return w.launcherAction(a, gtx, &w.commands, icons.Search, "Show all commands", paletteShortcut)
					},
				)
			}),
		}

		if len(recent) > 0 {
			rows := make([]layout.Widget, 0, len(recent))

			for _, host := range recent {
				rows = append(rows, func(gtx C) D {
					return layout.Inset{Left: launcherRowInset, Right: launcherRowInset}.Layout(gtx, func(gtx C) D {
						return w.recentRow(a, gtx, host)
					})
				})
			}

			children = append(children,
				layout.Rigid(kit.Gap(24)),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 4, Bottom: 8}.Layout(gtx, func(gtx C) D { return k.PanelTitle(gtx, "Recent") })
				}),
				layout.Rigid(func(gtx C) D { return w.card(a, gtx, rows...) }),
			)
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (w *Screen) card(a base.Host, gtx C, rows ...layout.Widget) D {
	th := a.Kit().Th
	padding := gtx.Dp(launcherPadding)

	macro := op.Record(gtx.Ops)
	inner := gtx
	inner.Constraints.Min.X = gtx.Constraints.Max.X - 2*padding
	inner.Constraints.Max.X = inner.Constraints.Min.X
	offset := op.Offset(image.Pt(padding, padding)).Push(gtx.Ops)
	children := make([]layout.FlexChild, 0, len(rows))

	for _, row := range rows {
		children = append(children, layout.Rigid(row))
	}

	content := layout.Flex{Axis: layout.Vertical}.Layout(inner, children...)
	offset.Pop()
	call := macro.Stop()

	size := image.Pt(gtx.Constraints.Max.X, content.Size.Y+2*padding)
	box := image.Rectangle{Max: size}
	radius := gtx.Dp(th.RadiusLarge)
	kit.RRect(gtx, box, radius, th.Popup)
	kit.Border(gtx, box, radius, 1, th.Border)
	call.Add(gtx.Ops)

	return D{Size: size}
}

func (w *Screen) launcherAction(a base.Host, gtx C, row *kit.Row, icon *icons.Icon, label, shortcut string) D {
	k := a.Kit()
	th := k.Th
	hover := k.Hover(gtx, kit.Key(row, 9), row.Hovered())

	return k.Row(gtx, row, kit.RowOpts{Height: launcherRow}, func(gtx C) D {
		return layout.Inset{Left: launcherRowInset, Right: launcherRowInset}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return icon.Layout(gtx, 16, kit.Lerp(th.TextMuted, th.Text, hover)) }),
				layout.Rigid(kit.Gap(12)),
				layout.Flexed(1, func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Color: kit.Lerp(th.TextMuted, th.Text, 0.5+hover/2), MaxLines: 1}, label)
				}),
				layout.Rigid(func(gtx C) D {
					if shortcut == "" {
						return D{}
					}

					return keycaps(k, gtx, shortcut)
				}),
			)
		})
	})
}

func keycaps(k *kit.Kit, gtx C, shortcut string) D {
	th := k.Th
	parts := strings.Split(keys.Label(shortcut), shortcutSeparator)
	children := make([]layout.FlexChild, 0, 2*len(parts))

	for index, part := range parts {
		if index > 0 {
			children = append(children, layout.Rigid(kit.Gap(4)))
		}

		children = append(children, layout.Rigid(func(gtx C) D {
			height := gtx.Dp(keycapHeight)
			macro := op.Record(gtx.Ops)
			label := layout.Inset{Left: keycapPadX, Right: keycapPadX}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = height
				return layout.Center.Layout(gtx, func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, part)
				})
			})
			call := macro.Stop()

			box := image.Rectangle{Max: image.Pt(max(label.Size.X, height), height)}
			radius := gtx.Dp(th.RadiusSmall)
			kit.RRect(gtx, box, radius, th.Field)
			kit.Border(gtx, box, radius, 1, th.FieldLine)
			offset := op.Offset(image.Pt((box.Max.X-label.Size.X)/2, 0)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			offset.Pop()

			return D{Size: box.Max}
		}))
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}
