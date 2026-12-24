package settings

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/kit"
)

const (
	heroPadding = unit.Dp(24)
	heroArtGap  = unit.Dp(20)
	heroLift    = 0.06
)

type hero struct {
	art      layout.Widget
	title    string
	subtitle string
	pill     string
	action   layout.Widget
}

func heroCard(ui *kit.Kit, gtx Context, hero hero) Dimensions {
	th := ui.Th

	return layout.Inset{Bottom: groupGap}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		macro := op.Record(gtx.Ops)
		dims := layout.UniformInset(heroPadding).Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(hero.art),
				layout.Rigid(kit.Gap(heroArtGap)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeTitle, Weight: font.SemiBold}, hero.title)
						}),
						layout.Rigid(kit.Gap(4)),
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 2}, hero.subtitle)
						}),
						layout.Rigid(func(gtx Context) Dimensions {
							if hero.pill == "" {
								return Dimensions{}
							}

							return layout.Inset{Top: 12}.Layout(gtx, func(gtx Context) Dimensions { return heroPill(ui, gtx, hero.pill) })
						}),
					)
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					if hero.action == nil {
						return Dimensions{}
					}

					return layout.Inset{Left: heroArtGap}.Layout(gtx, hero.action)
				}),
			)
		})
		call := macro.Stop()
		box := image.Rectangle{Max: dims.Size}
		radius := gtx.Dp(th.RadiusLarge)
		kit.RRect(gtx, box, radius, kit.Lerp(th.Editor, th.Text, heroLift))
		call.Add(gtx.Ops)
		kit.Border(gtx, box, radius, 1, th.Border)
		return dims
	})
}

func heroPill(ui *kit.Kit, gtx Context, text string) Dimensions {
	th := ui.Th
	gtx.Constraints.Min.X = 0
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 10, Right: 10, Top: 4, Bottom: 4}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, Mono: true, MaxLines: 1}, text)
	})
	call := macro.Stop()
	kit.RRect(gtx, image.Rectangle{Max: dims.Size}, dims.Size.Y/2, th.Field)
	call.Add(gtx.Ops)
	return dims
}
