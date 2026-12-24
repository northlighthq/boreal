package welcome

import (
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/mark"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	launcherWidth    = unit.Dp(400)
	launcherRow      = unit.Dp(40)
	launcherPadding  = unit.Dp(6)
	launcherRowInset = unit.Dp(12)
	launcherTitle    = "Windgate"
	launcherSubtitle = "Connect to a server or start a local terminal."
	newHostShortcut  = "Ctrl+Shift+N"
	newTermShortcut  = "Ctrl+Shift+T"
	paletteShortcut  = "Ctrl+Shift+P"
)

func (w *Screen) launcher(a base.Host, gtx C, recent []vault.Host) D {
	k := a.Kit()
	th := k.Th

	if w.shownAt.IsZero() && a.Settings().Onboarded {
		w.shownAt = gtx.Now
	}

	return layout.Center.Layout(gtx, func(gtx C) D {
		width := min(gtx.Constraints.Max.X-gtx.Dp(48), gtx.Dp(launcherWidth))
		gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}

		step := 0
		rise := func(widget layout.Widget) layout.FlexChild {
			step++
			return layout.Rigid(w.rise(widget, step-1))
		}

		children := []layout.FlexChild{
			rise(func(gtx C) D {
				return layout.Center.Layout(gtx, func(gtx C) D { return mark.Layout(gtx, th.Name, th.LogoSize) })
			}),
			layout.Rigid(kit.Gap(20)),
			rise(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeTitle, Weight: font.SemiBold, Align: text.Middle}, launcherTitle)
			}),
			layout.Rigid(kit.Gap(6)),
			rise(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Color: th.TextMuted, Align: text.Middle}, launcherSubtitle)
			}),
			layout.Rigid(kit.Gap(28)),
			rise(func(gtx C) D {
				return w.card(gtx,
					func(gtx C) D {
						return w.launcherAction(a, gtx, &w.newTerm, icons.Terminal, "New terminal", newTermShortcut)
					},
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
				rise(func(gtx C) D {
					return layout.Inset{Left: 4, Bottom: 8}.Layout(gtx, func(gtx C) D { return k.PanelTitle(gtx, "Recent") })
				}),
				rise(func(gtx C) D { return w.card(gtx, rows...) }),
			)
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (w *Screen) rise(widget layout.Widget, step int) layout.Widget {
	return func(gtx C) D {
		if w.shownAt.IsZero() {
			return widget(gtx)
		}

		elapsed := gtx.Now.Sub(w.shownAt) - time.Duration(step)*riseStagger
		progress := min(max(float32(elapsed.Seconds()/riseDuration.Seconds()), 0), 1)

		if progress >= 1 {
			return widget(gtx)
		}

		gtx.Execute(op.InvalidateCmd{})
		eased := 1 - (1-progress)*(1-progress)*(1-progress)
		defer paint.PushOpacity(gtx.Ops, eased).Pop()
		defer op.Offset(image.Pt(0, int((1-eased)*float32(gtx.Dp(riseDistance))))).Push(gtx.Ops).Pop()
		return widget(gtx)
	}
}

const (
	riseDuration = 420 * time.Millisecond
	riseStagger  = 55 * time.Millisecond
	riseDistance = unit.Dp(10)
)

func (w *Screen) card(gtx C, rows ...layout.Widget) D {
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

					return k.Shortcut(gtx, shortcut)
				}),
			)
		})
	})
}
