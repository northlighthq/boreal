package desktop

import (
	"image"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/mark"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

type activityItem struct {
	index int
	icon  *icons.Icon
}

func (tools *tools) activity() []activityItem {
	return []activityItem{
		{tools.indexOf(tools.hosts), icons.LucideServer},
		{tools.indexOf(tools.sftp), icons.LucideFolder},
		{tools.indexOf(tools.snippets), icons.LucideCode},
		{tools.indexOf(tools.keys), icons.LucideKey},
		{tools.indexOf(tools.forwards), icons.LucideCable},
		{tools.indexOf(tools.known), icons.LucideFingerprint},
	}
}

func (chrome *chrome) activityBar(app *App, gtx Context) Dimensions {
	chrome.handleNav(app, gtx)

	height := gtx.Constraints.Max.Y
	width := gtx.Dp(app.th().RailWidth)
	size := image.Pt(width, height)
	gtx.Constraints = layout.Exact(size)

	top := gtx.Dp(headerHeight)

	if app.trafficLights() {
		top += gtx.Dp(macLogoHeight)
	}

	moveArea(gtx, image.Pt(width, top))

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(width, top))
			home := homeBox(gtx, app.th())
			defer op.Offset(image.Pt((width-home.X)/2, top-gtx.Dp(headerHeight)+titleLine(gtx)-home.Y/2)).Push(gtx.Ops).Pop()
			chrome.homeButton(app, gtx)
			return Dimensions{Size: image.Pt(width, top)}
		}),
		layout.Rigid(kit.Gap(app.th().RailGroupGap)),
		layout.Rigid(func(gtx Context) Dimensions {
			var items []layout.FlexChild

			for _, it := range app.tools.activity() {
				index := it.index
				tw := app.tools.list[index]
				active := app.tools.open[base.Left] == index && app.docked[base.Left] == nil
				items = append(items, layout.Rigid(func(gtx Context) Dimensions {
					return chrome.activityButton(app, gtx, &app.tools.rows[index], it.icon, tw.Title(), toolShortcut(index), active, false)
				}))
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
		}),
		layout.Flexed(1, func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(0, gtx.Constraints.Min.Y)} }),
		layout.Rigid(func(gtx Context) Dimensions {
			label := upgradeLabel(app.Update())

			if label == "" {
				return Dimensions{}
			}

			return chrome.activityButton(app, gtx, &chrome.upgrade, icons.Download, label, "", false, true)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions { return chrome.avatarButton(app, gtx) })
		}),
	)

	return Dimensions{Size: size}
}

func titleLine(gtx Context) int {
	return gtx.Dp(titleTop) + gtx.Dp(titleButton)/2
}

func (chrome *chrome) homeButton(app *App, gtx Context) Dimensions {
	ui := app.kit

	if ev := chrome.home.Update(gtx); ev.Click {
		app.ws.show(-1)
	}

	size := homeBox(gtx, ui.Th)
	nested := gtx
	nested.Constraints = layout.Exact(size)
	ui.Row(nested, &chrome.home, kit.RowOpts{Height: homeButtonSize, Plain: true}, func(gtx Context) Dimensions { return Dimensions{} })

	logoSize := mark.IconSize(ui.Th.Name)
	logo := mark.Size(gtx, ui.Th.Name, logoSize)
	off := op.Offset(image.Pt((size.X-logo.X)/2, (size.Y-logo.Y)/2)).Push(gtx.Ops)
	mark.Layout(gtx, ui.Th.Name, logoSize)
	off.Pop()

	if chrome.home.Hovered() {
		chrome.tooltip(app, gtx, size, "Home", "")
	}

	return Dimensions{Size: size}
}

func homeBox(gtx Context, th *theme.Theme) image.Point {
	box := gtx.Dp(homeButtonSize)
	logo := mark.Size(gtx, th.Name, mark.IconSize(th.Name))

	return image.Pt(max(box, logo.X+gtx.Dp(homeButtonPadding)), box)
}

func (chrome *chrome) activityButton(app *App, gtx Context, row *kit.Row, ic *icons.Icon, label, shortcut string, active, lit bool) Dimensions {
	ui := app.kit
	th := app.th()
	width := gtx.Dp(app.th().RailWidth)
	height := gtx.Dp(th.RailItemHeight)
	size := image.Pt(width, height)

	hv := ui.Hover(gtx, kit.Key(row, 9), row.Hovered())
	on := ui.Animated(gtx, kit.Key(row, 10), kit.B2F(active), kit.Fast)
	fg := kit.Lerp(kit.Lerp(th.TextFaint, th.Text, hv), th.Text, on)

	if lit {
		fg = th.Accent
	}

	nested := gtx
	nested.Constraints = layout.Exact(size)
	ui.Row(nested, row, kit.RowOpts{Height: th.RailItemHeight, Plain: true}, func(gtx Context) Dimensions { return Dimensions{} })

	if bg := kit.Lerp(kit.Fade(th.Hover, hv), th.Selection, on); bg.A > 0 && !th.PlainIcons {
		box := gtx.Dp(36)
		x, y := (width-box)/2, (height-box)/2
		kit.RRect(gtx, image.Rect(x, y, x+box, y+box), gtx.Dp(th.Radius), bg)
	}

	if th.RailIndicator && on > 0 {
		bar := gtx.Dp(railIndicatorHeight)
		y := (height - bar) / 2
		kit.RRect(gtx, image.Rect(0, y, gtx.Dp(railIndicatorWidth), y+bar), gtx.Dp(railIndicatorWidth), kit.Fade(th.Text, on))
	}

	px := gtx.Dp(20)
	off := op.Offset(image.Pt((width-px)/2, (height-px)/2)).Push(gtx.Ops)
	ic.Layout(gtx, 20, fg)
	off.Pop()

	if !row.Hovered() && chrome.tipOff == row {
		chrome.tipOff = nil
	}

	if row.Hovered() && chrome.tipOff != row {
		chrome.tooltip(app, gtx, size, label, shortcut)
	}

	return Dimensions{Size: size}
}

func (chrome *chrome) handleNav(app *App, gtx Context) {
	if chrome.search.Clicked(gtx) {
		app.palette.Show()
	}

	if ev := chrome.upgrade.Update(gtx); ev.Click {
		switch app.Update().State {
		case base.UpdateAvailable, base.UpdateFailed:
			app.DownloadUpdate()
		case base.UpdateReady:
			app.RestartToUpdate()
		}
	}

	if ev := chrome.settings.Update(gtx); ev.Click {
		chrome.tipOff = &chrome.settings
		app.OpenSettings()
	}

	for index := range app.tools.list {
		if ev := app.tools.rows[index].Update(gtx); ev.Click {
			chrome.tipOff = &app.tools.rows[index]
			app.docked[base.Left] = nil
			app.tools.toggleIndex(app, index)
		}
	}
}

func upgradeLabel(info base.UpdateInfo) string {
	switch info.State {
	case base.UpdateAvailable:
		return "Update to " + info.Version
	case base.UpdateDownloading:
		return "Downloading update… " + strconv.Itoa(int(info.Progress*100)) + "%"
	case base.UpdateReady:
		return "Restart to update"
	case base.UpdateFailed:
		if info.Version != "" {
			return "Retry update"
		}
	}

	return ""
}

func toolShortcut(index int) string {
	if index < 0 || index >= toolShortcutCount {
		return ""
	}

	return "Alt+" + strconv.Itoa(index+1)
}
