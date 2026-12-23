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

func (t *tools) activity() []activityItem {
	return []activityItem{
		{t.indexOf(t.hosts), icons.LucideServer},
		{t.indexOf(t.sftp), icons.LucideFolder},
		{t.indexOf(t.snippets), icons.LucideCode},
		{t.indexOf(t.keys), icons.LucideKey},
		{t.indexOf(t.forwards), icons.LucideCable},
		{t.indexOf(t.known), icons.LucideFingerprint},
	}
}

func (c *chrome) activityBar(a *App, gtx C) D {
	c.handleNav(a, gtx)

	height := gtx.Constraints.Max.Y
	width := gtx.Dp(a.th().RailWidth)
	size := image.Pt(width, height)
	gtx.Constraints = layout.Exact(size)

	top := gtx.Dp(headerHeight)

	if a.trafficLights() {
		top += gtx.Dp(macLogoHeight)
	}

	moveArea(gtx, image.Pt(width, top))

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(width, top))
			home := homeBox(gtx, a.th())
			defer op.Offset(image.Pt((width-home.X)/2, top-gtx.Dp(headerHeight)+titleLine(gtx)-home.Y/2)).Push(gtx.Ops).Pop()
			c.homeButton(a, gtx)
			return D{Size: image.Pt(width, top)}
		}),
		layout.Rigid(kit.Gap(a.th().RailGroupGap)),
		layout.Rigid(func(gtx C) D {
			var items []layout.FlexChild

			for _, it := range a.tools.activity() {
				i := it.index
				tw := a.tools.list[i]
				active := a.tools.open[base.Left] == i && a.docked[base.Left] == nil
				items = append(items, layout.Rigid(func(gtx C) D {
					return c.activityButton(a, gtx, &a.tools.rows[i], it.icon, tw.Title(), toolShortcut(i), active, false)
				}))
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
		}),
		layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(0, gtx.Constraints.Min.Y)} }),
		layout.Rigid(func(gtx C) D {
			label := upgradeLabel(a.Update())

			if label == "" {
				return D{}
			}

			return c.activityButton(a, gtx, &c.upgrade, icons.Download, label, "", false, true)
		}),
		layout.Rigid(func(gtx C) D { return c.avatarButton(a, gtx) }),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx C) D {
				return c.activityButton(a, gtx, &c.settings, icons.LucideGear, "Settings", settingsShortcut, false, false)
			})
		}),
	)

	return D{Size: size}
}

func titleLine(gtx C) int {
	return gtx.Dp(titleTop) + gtx.Dp(titleButton)/2
}

func (c *chrome) homeButton(a *App, gtx C) D {
	k := a.kit

	if ev := c.home.Update(gtx); ev.Click {
		a.ws.active = -1
	}

	size := homeBox(gtx, k.Th)
	g := gtx
	g.Constraints = layout.Exact(size)
	k.Row(g, &c.home, kit.RowOpts{Height: homeButtonSize, Plain: true}, func(gtx C) D { return D{} })

	logoSize := mark.IconSize(k.Th.Name)
	logo := mark.Size(gtx, k.Th.Name, logoSize)
	off := op.Offset(image.Pt((size.X-logo.X)/2, (size.Y-logo.Y)/2)).Push(gtx.Ops)
	mark.Layout(gtx, k.Th.Name, logoSize)
	off.Pop()

	if c.home.Hovered() {
		c.tooltip(a, gtx, size, "Home", "")
	}

	return D{Size: size}
}

func homeBox(gtx C, th *theme.Theme) image.Point {
	box := gtx.Dp(homeButtonSize)
	logo := mark.Size(gtx, th.Name, mark.IconSize(th.Name))

	return image.Pt(max(box, logo.X+gtx.Dp(homeButtonPadding)), box)
}

func (c *chrome) activityButton(a *App, gtx C, r *kit.Row, ic *icons.Icon, label, shortcut string, active, lit bool) D {
	k := a.kit
	th := a.th()
	width := gtx.Dp(a.th().RailWidth)
	height := gtx.Dp(th.RailItemHeight)
	size := image.Pt(width, height)

	hv := k.Hover(gtx, kit.Key(r, 9), r.Hovered())
	on := k.Animated(gtx, kit.Key(r, 10), kit.B2F(active), kit.Fast)
	fg := kit.Lerp(kit.Lerp(th.TextFaint, th.Text, hv), th.Text, on)

	if lit {
		fg = th.Accent
	}

	g := gtx
	g.Constraints = layout.Exact(size)
	k.Row(g, r, kit.RowOpts{Height: th.RailItemHeight, Plain: true}, func(gtx C) D { return D{} })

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

	if !r.Hovered() && c.tipOff == r {
		c.tipOff = nil
	}

	if r.Hovered() && c.tipOff != r {
		c.tooltip(a, gtx, size, label, shortcut)
	}

	return D{Size: size}
}

func (c *chrome) handleNav(a *App, gtx C) {
	if c.search.Clicked(gtx) {
		a.palette.Show()
	}

	if ev := c.upgrade.Update(gtx); ev.Click {
		switch a.Update().State {
		case base.UpdateAvailable, base.UpdateFailed:
			a.DownloadUpdate()
		case base.UpdateReady:
			a.RestartToUpdate()
		}
	}

	if ev := c.settings.Update(gtx); ev.Click {
		c.tipOff = &c.settings
		a.OpenSettings()
	}

	if ev := c.profile.Update(gtx); ev.Click {
		c.tipOff = &c.profile
		a.OpenProfile()
	}

	for i := range a.tools.list {
		if ev := a.tools.rows[i].Update(gtx); ev.Click {
			c.tipOff = &a.tools.rows[i]
			a.docked[base.Left] = nil
			a.tools.toggleIndex(a, i)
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
