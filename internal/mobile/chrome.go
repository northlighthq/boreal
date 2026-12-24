package mobile

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

type tab int

const (
	tabHosts tab = iota
	tabSessions
	tabKeys
	tabSettings
	tabCount
)

const (
	rootBarHeight   = unit.Dp(80)
	pushBarHeight   = unit.Dp(56)
	bottomBarHeight = unit.Dp(64)
	activeWidth     = unit.Dp(56)
	activeHeight    = unit.Dp(30)
	badgeSize       = unit.Dp(6)
)

var tabItems = [tabCount]struct {
	label string
	icon  *icons.Icon
}{
	tabHosts:    {"Hosts", icons.LucideServer},
	tabSessions: {"Sessions", icons.Terminal},
	tabKeys:     {"Keys", icons.LucideKey},
	tabSettings: {"Settings", icons.LucideGear},
}

func (app *App) topBar(gtx Context) Dimensions {
	if app.stack().CanPop() {
		return app.pushBar(gtx)
	}

	toolkit := app.kit
	th := toolkit.Th
	top := app.stack().Top()
	sub := ""

	if subtitled, ok := top.(ui.Subtitled); ok {
		sub = subtitled.Subtitle()
	}

	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(rootBarHeight)))

	return layout.Inset{Left: ui.Gutter, Right: 4, Bottom: 12}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.End}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				return layout.SW.Layout(gtx, func(gtx Context) Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions {
							return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextLarge, Weight: font.SemiBold, MaxLines: 1}, top.Title())
						}),
						layout.Rigid(func(gtx Context) Dimensions {
							if sub == "" {
								return Dimensions{}
							}

							return layout.Inset{Top: 2}.Layout(gtx, func(gtx Context) Dimensions {
								return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextSub, Color: th.TextMuted, MaxLines: 1}, sub)
							})
						}),
					)
				})
			}),
			layout.Rigid(app.actionButtons),
		)
	})
}

func (app *App) pushBar(gtx Context) Dimensions {
	toolkit := app.kit
	th := toolkit.Th
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(pushBarHeight)))

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 4}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.IconButton(gtx, toolkit, &app.back, icons.LucideArrowLeft, "Back", th.Text)
			})
		}),
		layout.Flexed(1, func(gtx Context) Dimensions {
			return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextBar, Weight: font.SemiBold, MaxLines: 1}, app.stack().Top().Title())
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Right: 4}.Layout(gtx, app.actionButtons)
		}),
	)
}

func (app *App) actionButtons(gtx Context) Dimensions {
	toolkit := app.kit
	th := toolkit.Th
	children := make([]layout.FlexChild, len(app.actions))

	for index, ac := range app.actions {
		if ac.Click.Clicked(gtx) && ac.Do != nil {
			ac.Do()
		}

		fg := th.Text

		if ac.Primary {
			fg = th.Accent
		}

		children[index] = layout.Rigid(func(gtx Context) Dimensions { return ui.IconButton(gtx, toolkit, ac.Click, ac.Icon, ac.Name, fg) })
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

func (app *App) bottomBar(gtx Context) Dimensions {
	toolkit := app.kit
	th := toolkit.Th
	width := gtx.Constraints.Max.X
	height := gtx.Dp(bottomBarHeight)
	kit.Rect(gtx, image.Rect(0, 0, width, height), th.Panel)
	kit.Rect(gtx, image.Rect(0, 0, width, max(gtx.Dp(1)/2, 1)), th.Divider)

	children := make([]layout.FlexChild, tabCount)

	for index := range tabCount {
		children[index] = layout.Flexed(1, func(gtx Context) Dimensions { return app.tabButton(gtx, index) })
	}

	gtx.Constraints = layout.Exact(image.Pt(width, height))
	return layout.Flex{}.Layout(gtx, children...)
}

func (app *App) tabButton(gtx Context, tab tab) Dimensions {
	toolkit := app.kit
	th := toolkit.Th
	item := tabItems[tab]
	on := toolkit.Animated(gtx, kit.Key(&app.tabBtns[tab], 0), kit.B2F(tab == app.tab), kit.Normal)
	fg := kit.Lerp(th.TextMuted, th.Text, on)
	badge := tab == tabSessions && len(app.sessions) > 0

	return app.tabBtns[tab].Layout(gtx, func(gtx Context) Dimensions {
		ui.Choice(gtx, "", tab == app.tab)
		gtx.Constraints.Min = gtx.Constraints.Max
		return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					size := image.Pt(gtx.Dp(activeWidth), gtx.Dp(activeHeight))
					area := image.Rectangle{Max: size}

					if on > 0 {
						kit.RRect(gtx, area, gtx.Dp(th.Radius), kit.Fade(th.Selection, on))
					}

					if badge {
						side := gtx.Dp(badgeSize)
						x := size.X/2 + gtx.Dp(8)
						y := gtx.Dp(4)
						kit.RRect(gtx, image.Rect(x, y, x+side, y+side), side/2, th.Accent)
					}

					gtx.Constraints = layout.Exact(size)
					return layout.Center.Layout(gtx, func(gtx Context) Dimensions { return item.icon.Layout(gtx, 20, fg) })
				}),
				layout.Rigid(ui.Gap(4)),
				layout.Rigid(func(gtx Context) Dimensions {
					return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextCaption, Color: fg, MaxLines: 1}, item.label)
				}),
			)
		})
	})
}
