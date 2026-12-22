package hosts

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	startRowHeight = unit.Dp(52)
	startIconBox   = unit.Dp(32)
	startIconSize  = 16
	startInset     = unit.Dp(12)
	startRowGap    = unit.Dp(2)
)

type startAction struct {
	click *widget.Clickable
	icon  *icons.Icon
	title string
	hint  string
}

func (p *Panel) gettingStarted(a base.Host, gtx C) D {
	k := a.Kit()
	th := k.Th
	actions := []startAction{
		{&p.emptyAdd, icons.Add, "New host", "Add a server by hand"},
		{&p.emptyImport, icons.Download, "Import ~/.ssh/config", "Bring the hosts you already use"},
		{&p.emptyBackup, icons.Upload, "Restore a backup", "From a .windgate or .platty file"},
	}

	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: startInset, Right: startInset, Top: 8, Bottom: 4}.Layout(gtx, func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Weight: font.SemiBold}, "Get started")
			})
		}),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: startInset, Right: startInset, Bottom: 12}.Layout(gtx, func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, "Your hosts show up here. Double click one to connect.")
			})
		}),
	}

	for _, action := range actions {
		children = append(children, layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 6, Right: 6, Bottom: startRowGap}.Layout(gtx, func(gtx C) D { return startRow(k, gtx, action) })
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func startRow(k *kit.Kit, gtx C, action startAction) D {
	th := k.Th

	return action.click.Layout(gtx, func(gtx C) D {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(startRowHeight))
		hover := k.Hover(gtx, kit.Key(action.click, 0), action.click.Hovered())

		if hover > 0 {
			kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.Radius), kit.Fade(th.Hover, hover))
		}

		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					side := gtx.Dp(startIconBox)
					box := image.Rectangle{Max: image.Pt(side, side)}
					kit.RRect(gtx, box, gtx.Dp(th.RadiusSmall), th.Field)
					kit.Border(gtx, box, gtx.Dp(th.RadiusSmall), 1, th.FieldLine)
					gtx.Constraints = layout.Exact(box.Max)
					return layout.Center.Layout(gtx, func(gtx C) D { return action.icon.Layout(gtx, startIconSize, th.Text) })
				}),
				layout.Rigid(kit.Gap(12)),
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return k.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, action.title)
						}),
						layout.Rigid(kit.Gap(2)),
						layout.Rigid(func(gtx C) D {
							return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 1}, action.hint)
						}),
					)
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return D{Size: size}
	})
}
