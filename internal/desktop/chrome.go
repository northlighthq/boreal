package desktop

import (
	"image"
	"image/color"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/avatar"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/mark"
	"github.com/northlighthq/windgate/internal/common/metrics"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/titlebar"
)

const (
	sidebarWidth        = unit.Dp(260)
	sidebarFormWidth    = unit.Dp(330)
	sidebarTopHeight    = unit.Dp(60)
	macLogoHeight       = unit.Dp(40)
	headerHeight        = unit.Dp(52)
	cardMargin          = unit.Dp(8)
	dockLine            = unit.Dp(1)
	windowButtonWidth   = unit.Dp(38)
	titleButton         = unit.Dp(28)
	titleIcon           = unit.Dp(16)
	titleTop            = headerHeight - tabHeight + (tabHeight-titleButton)/2
	navRowHeight        = unit.Dp(32)
	homeButtonSize      = unit.Dp(36)
	homeButtonPadding   = unit.Dp(10)
	railIndicatorWidth  = unit.Dp(2)
	railIndicatorHeight = unit.Dp(18)
)

var closeHover = color.NRGBA{R: 0xc4, G: 0x2b, B: 0x1c, A: 0xff}

type chrome struct {
	tipOff     *kit.Row
	tip        tooltipState
	sideToggle widget.Clickable
	sideShown  int
	sideSwap   kit.Anim
	home       kit.Row
	settings   kit.Row
	profile    kit.Row
	photo      avatar.Photo
	upgrade    kit.Row

	search     widget.Clickable
	newTab     widget.Clickable
	newTabMenu kit.Menu
	newTabTag  bool
	newTabAt   image.Point
	moreTabs   widget.Clickable
	metrics    metrics.Bar
	tabMenu    kit.Menu
	hiddenTabs []int
	tabCtx     kit.Menu
	ctxTab     *Tab
	renaming   *Tab
	rename     kit.InlineEdit
	tabPos     map[*Tab][2]int
	stripX     int
	stripSpan  int
	settingsX  int
	settingsW  int
	sheetSize  image.Point
	strip      tabStrip
	splitR     widget.Clickable
	splitD     widget.Clickable
	toolPanel  widget.Clickable
	minimize   widget.Clickable
	maximize   widget.Clickable
	close      widget.Clickable
}

func (c *chrome) shell(a *App, gtx C) D {
	th := a.th()
	kit.Fill(gtx, th.Window)

	left := 0
	size := gtx.Constraints.Max
	dims := layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			d := c.activityBar(a, gtx)
			left += d.Size.X
			return d
		}),
		layout.Rigid(func(gtx C) D {
			d := c.sidebar(a, gtx)
			left += d.Size.X
			return d
		}),
		layout.Flexed(1, func(gtx C) D { return c.main(a, gtx) }),
	)
	a.palette.Area = image.Rect(left, gtx.Dp(headerHeight), size.X, size.Y)
	return dims
}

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

func (c *chrome) tooltip(a *App, gtx C, anchor image.Point, label, shortcut string) {
	c.placeTooltip(a, gtx, anchor, label, shortcut, tipRight)
}

func (c *chrome) placeTooltip(a *App, gtx C, anchor image.Point, label, shortcut string, place tipPlacement) {
	if c.tip.label != label || gtx.Now.Sub(c.tip.seen) > tooltipGap {
		c.tip.label, c.tip.since = label, gtx.Now
		c.tip.show.Set(0)
	}

	c.tip.seen = gtx.Now

	if wait := c.tip.since.Add(tooltipDelay); gtx.Now.Before(wait) {
		gtx.Execute(op.InvalidateCmd{At: wait})
		return
	}

	k := a.kit
	th := a.th()
	shown := c.tip.show.Animate(gtx, 1, kit.Fast)
	fill := th.Popup

	if th.Chrome.Glass {
		fill = th.GlassRaised
	}

	rec := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(tooltipMaxWidth), gtx.Dp(tooltipMaxHeight))}
	macro := op.Record(g.Ops)
	text := layout.Inset{Left: 10, Right: 8, Top: 6, Bottom: 6}.Layout(g, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Text, Weight: font.Medium}, label)
			}),
			layout.Rigid(func(gtx C) D {
				if shortcut == "" {
					return D{}
				}

				return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D { return k.Shortcut(gtx, shortcut) })
			}),
		)
	})
	body := macro.Stop()

	arrow := gtx.Dp(tooltipArrow)
	slide := int(float32(gtx.Dp(tooltipSlide)) * (1 - shown))
	box := image.Rectangle{Max: text.Size}
	size := f32.Pt(float32(text.Size.X), float32(text.Size.Y))
	var origin image.Point
	var tip, sideA, sideB f32.Point

	switch place {
	case tipBelowStart, tipBelowEnd:
		origin = image.Pt(0, anchor.Y+arrow+gtx.Dp(4)-slide)
		tipX := float32(anchor.X) / 2

		if place == tipBelowEnd {
			origin.X = anchor.X - text.Size.X
			tipX = size.X - float32(anchor.X)/2
		}

		tip, sideA, sideB = f32.Pt(tipX, -float32(arrow)), f32.Pt(tipX-float32(arrow), 0), f32.Pt(tipX+float32(arrow), 0)
	default:
		origin = image.Pt(anchor.X+arrow+gtx.Dp(2)-slide, (anchor.Y-text.Size.Y)/2)
		tip, sideA, sideB = f32.Pt(-float32(arrow), size.Y/2), f32.Pt(0, size.Y/2-float32(arrow)), f32.Pt(0, size.Y/2+float32(arrow))
	}

	fade := paint.PushOpacity(gtx.Ops, shown)
	off := op.Offset(origin).Push(gtx.Ops)
	var tail clip.Path
	tail.Begin(gtx.Ops)
	tail.MoveTo(sideA)
	tail.LineTo(tip)
	tail.LineTo(sideB)
	tail.Close()
	paint.FillShape(gtx.Ops, fill, clip.Outline{Path: tail.End()}.Op())
	kit.RRect(gtx, box, gtx.Dp(th.RadiusSmall), fill)
	kit.Border(gtx, box, gtx.Dp(th.RadiusSmall), 1, th.Border)
	body.Add(gtx.Ops)
	off.Pop()
	fade.Pop()
	op.Defer(gtx.Ops, rec.Stop())
}

func (c *chrome) sidebar(a *App, gtx C) D {
	k := a.kit

	a.ws.update(a, gtx)

	if c.sideToggle.Clicked(gtx) {
		a.tools.toggleSide(a, base.Left)
	}

	full := gtx.Dp(a.tools.width[base.Left])

	if a.docked[base.Left] != nil {
		full = gtx.Dp(sidebarFormWidth)
	}

	room := gtx.Constraints.Max.X - gtx.Dp(minMainWidth)
	full = min(full, room)

	if i := a.tools.open[base.Left]; i >= 0 {
		a.tools.shown[base.Left] = i
	}

	target := float32(0)

	if a.tools.open[base.Left] >= 0 && full >= gtx.Dp(minPanelWidth) {
		target = float32(full)
	}

	width := int(k.Animated(gtx, kit.Key(&c.sideToggle, 0), target, kit.Slow))

	if target > 0 && width >= gtx.Dp(minPanelWidth) {
		full = width
	}

	if width <= 0 || a.tools.shown[base.Left] < 0 {
		return D{}
	}

	height := gtx.Constraints.Max.Y
	defer clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(width-full, 0)).Push(gtx.Ops).Pop()

	if p := float32(width) / float32(full); p < 1 {
		defer paint.PushOpacity(gtx.Ops, p*p).Pop()
	}

	gtx.Constraints = layout.Exact(image.Pt(full, height))
	tw := a.tools.list[a.tools.shown[base.Left]]

	if shown := a.tools.shown[base.Left] + 1; shown != c.sideShown {
		if c.sideShown != 0 {
			c.sideSwap.Set(0)
		}

		c.sideShown = shown
	}

	swap := c.sideSwap.Animate(gtx, 1, kit.Slow)

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return c.sidebarTop(a, gtx) }),
		layout.Flexed(1, func(gtx C) D {
			return dockInset(a, layout.Inset{Right: cardMargin, Bottom: cardMargin}).Layout(gtx, func(gtx C) D {
				return c.island(a, gtx, func(gtx C) D {
					if a.docked[base.Left] != nil {
						return layout.Inset{Left: 8, Right: 8, Top: 8}.Layout(gtx, func(gtx C) D {
							a.layoutDocked(gtx, base.Left)
							return D{Size: gtx.Constraints.Max}
						})
					}

					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return layout.Inset{Left: 14, Right: 14, Top: 10}.Layout(gtx, func(gtx C) D { return c.searchBar(a, gtx) })
						}),
						layout.Flexed(1, func(gtx C) D {
							if swap < 1 {
								defer paint.PushOpacity(gtx.Ops, swap).Pop()
							}

							if tw == base.Tool(a.tools.hosts) {
								return a.tools.hosts.Sidebar(gtx)
							}

							return c.toolView(a, gtx, tw)
						}),
					)
				})
			})
		}),
	)

	if a.docked[base.Left] == nil {
		a.tools.resize(a, gtx, base.Left)
		grab := gtx.Dp(resizeGrab)
		edge := full - 1
		area := clip.Rect(image.Rect(edge-grab/2, 0, edge+grab/2, height)).Push(gtx.Ops)
		a.tools.drag[base.Left].Add(gtx.Ops)
		pointer.CursorColResize.Add(gtx.Ops)
		area.Pop()
	}

	return D{Size: image.Pt(width, height)}
}

func (c *chrome) toolView(a *App, gtx C, tw base.Tool) D {
	k := a.kit

	return layout.Inset{Left: 8, Right: 8, Bottom: 8}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 12, Right: 4, Top: 18, Bottom: 4}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.Y = gtx.Dp(26)
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx C) D {
							return k.PanelTitle(gtx, tw.Title())
						}),
						layout.Rigid(func(gtx C) D { return tw.Actions(gtx) }),
					)
				})
			}),
			layout.Flexed(1, func(gtx C) D { return tw.Body(gtx) }),
		)
	})
}

func (c *chrome) sidebarTop(a *App, gtx C) D {
	th := a.th()
	k := a.kit
	height := headerHeight

	if a.trafficLights() {
		height += macLogoHeight
	}

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
	gtx.Constraints = layout.Exact(size)
	moveArea(gtx, size)

	layout.Inset{Left: 6, Right: 16, Top: height - headerHeight + titleTop}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(titleButton)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
			layout.Rigid(func(gtx C) D {
				return k.IconButtonSized(gtx, &c.sideToggle, icons.SidebarLeftClose, false, titleButton, titleIcon, th.TextFaint)
			}),
		)
	})

	return D{Size: size}
}

func (c *chrome) island(a *App, gtx C, w layout.Widget) D {
	th := a.th()
	size := gtx.Constraints.Max
	r := image.Rectangle{Max: size}
	radius := gtx.Dp(th.RadiusLarge)

	if th.Chrome.Docked {
		kit.Rect(gtx, r, th.Panel)
		gtx.Constraints = layout.Exact(size)
		w(gtx)
		return D{Size: size}
	}

	kit.RRect(gtx, r, radius, th.Editor)
	content := clip.UniformRRect(r, radius).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(size)
	w(gtx)
	content.Pop()
	kit.Border(gtx, r, radius, 1, th.Border)
	return D{Size: size}
}

const formSheetGap = unit.Dp(8)

func (c *chrome) formIsland(a *App, gtx C, w layout.Widget) D {
	if !a.th().Chrome.Docked {
		return c.island(a, gtx, w)
	}

	th := a.th()
	full := gtx.Constraints.Max
	gap := gtx.Dp(formSheetGap)
	radius := gtx.Dp(th.RadiusLarge)
	sheet := clip.RRect{Rect: image.Rect(gap, 0, full.X+radius, full.Y+radius), NW: radius}
	paint.FillShape(gtx.Ops, th.Editor, sheet.Op(gtx.Ops))
	content := sheet.Push(gtx.Ops)
	offset := op.Offset(image.Pt(gap, 0)).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(image.Pt(full.X-gap, full.Y))
	w(gtx)
	offset.Pop()
	content.Pop()
	paint.FillShape(gtx.Ops, th.Divider, clip.Stroke{Path: sheet.Path(gtx.Ops), Width: float32(gtx.Dp(dockLine))}.Op())
	return D{Size: full}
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

func (c *chrome) card(a *App, gtx C) D {
	th := a.th()
	size := gtx.Constraints.Max
	r := image.Rectangle{Max: size}
	radius := gtx.Dp(th.RadiusLarge)
	body := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return a.ws.layout(a, gtx) }),
			layout.Rigid(func(gtx C) D { return c.statusBar(a, gtx) }),
		)
	}

	if th.Chrome.Docked {
		sheet := clip.RRect{Rect: image.Rect(0, 0, size.X+radius, size.Y+radius), NW: radius}

		if a.docked[base.Right] != nil && a.tools.open[base.Right] >= 0 {
			sheet = clip.RRect{Rect: image.Rect(0, 0, size.X, size.Y+radius), NW: radius, NE: radius}
		}

		c.sheetSize = size
		fill := th.Editor

		if a.showingTerminal() {
			fill = th.Background
		}

		if !a.showingTerminal() || !a.termImage.loaded {
			paint.FillShape(gtx.Ops, fill, sheet.Op(gtx.Ops))
		}
		content := sheet.Push(gtx.Ops)

		if a.showingTerminal() {
			a.paintTermImage(gtx, size, gtx.Dp(headerHeight))
		}

		gtx.Constraints = layout.Exact(size)
		body(gtx)
		content.Pop()
		paint.FillShape(gtx.Ops, th.Divider, clip.Stroke{Path: sheet.Path(gtx.Ops), Width: float32(gtx.Dp(dockLine))}.Op())
		return D{Size: size}
	}

	kit.RRect(gtx, r, radius, th.Editor)
	content := clip.UniformRRect(r, radius).Push(gtx.Ops)

	if a.showingTerminal() {
		a.paintTermImage(gtx, size, 0)
	}

	gtx.Constraints = layout.Exact(size)
	body(gtx)
	content.Pop()
	kit.Border(gtx, r, radius, 1, th.Border)
	return D{Size: size}
}

func (c *chrome) header(a *App, gtx C) D {
	th := a.th()
	k := a.kit
	c.handleHeader(a, gtx)

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(headerHeight))
	gtx.Constraints = layout.Exact(size)
	moveArea(gtx, size)

	pane := a.ws.activePane()
	icon := func(clk *widget.Clickable, ic *icons.Icon, label, shortcut string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			dims := k.IconButtonSized(gtx, clk, ic, false, titleButton, titleIcon, th.TextMuted)
			c.buttonTip(a, gtx, clk, dims.Size, label, shortcut, tipBelowEnd)
			return dims
		})
	}

	children := []layout.FlexChild{}
	c.stripX = 0
	leading := func(child layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			dims := child(gtx)
			c.stripX += dims.Size.X
			return dims
		})
	}

	if a.tools.open[base.Left] < 0 {
		children = append(children,
			leading(a.trafficLightsGap),
			leading(func(gtx C) D {
				dims := k.IconButtonSized(gtx, &c.sideToggle, icons.SidebarLeftOpen, false, titleButton, titleIcon, th.TextMuted)
				c.buttonTip(a, gtx, &c.sideToggle, dims.Size, "Show sidebar", "", tipBelowStart)
				return dims
			}),
			leading(kit.Gap(8)),
		)
	}

	children = append(children,
		layout.Flexed(1, func(gtx C) D { return c.tabStrip(a, gtx) }),
		layout.Rigid(kit.Gap(8)),
	)

	if pane != nil {
		children = append(children, icon(&c.splitR, icons.SplitRight, "Split right", "Ctrl+Shift+D"), icon(&c.splitD, icons.SplitDown, "Split down", "Ctrl+Shift+E"))
	}

	if a.docked[base.Right] != nil {
		panelIcon := icons.SidebarRightOpen

		if a.tools.open[base.Right] >= 0 {
			panelIcon = icons.SidebarRightClose
		}

		children = append(children, icon(&c.toolPanel, panelIcon, "Toggle side panel", ""))
	}

	children = append(children,
		layout.Rigid(func(gtx C) D {
			if titlebar.Native {
				return D{}
			}

			size := image.Pt(gtx.Dp(17), gtx.Dp(16))
			kit.Rect(gtx, image.Rect(gtx.Dp(8), 0, gtx.Dp(9), size.Y), th.Divider)
			return D{Size: size}
		}),
		layout.Rigid(func(gtx C) D { return c.windowControls(a, gtx) }),
	)

	left := unit.Dp(12)

	if a.tools.open[base.Left] < 0 {
		left = 0
	}

	layout.Inset{Left: left, Right: 8, Top: headerHeight - tabHeight}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(tabHeight)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
	return D{Size: size}
}

func (c *chrome) handleHeader(a *App, gtx C) {
	if c.minimize.Clicked(gtx) {
		a.win.Perform(system.ActionMinimize)
	}

	if c.maximize.Clicked(gtx) {
		if a.maximized {
			a.win.Perform(system.ActionUnmaximize)
		} else {
			a.win.Perform(system.ActionMaximize)
		}
	}

	if c.close.Clicked(gtx) {
		a.win.Perform(system.ActionClose)
	}

	if c.splitR.Clicked(gtx) {
		a.ws.split(a, true)
	}

	if c.splitD.Clicked(gtx) {
		a.ws.split(a, false)
	}

	if c.toolPanel.Clicked(gtx) {
		a.tools.toggleSide(a, base.Right)
	}
}

func (c *chrome) searchBar(a *App, gtx C) D {
	k := a.kit
	th := a.th()

	return c.search.Layout(gtx, func(gtx C) D {
		w := gtx.Constraints.Max.X
		h := gtx.Dp(32)
		size := image.Pt(w, h)
		r := image.Rectangle{Max: size}
		radius := gtx.Dp(th.RadiusSmall)

		hv := k.Hover(gtx, kit.Key(&c.search, 0), c.search.Hovered())
		fill := kit.Lerp(kit.Fade(th.Hover, 1.4), th.Selection, hv)

		if th.SearchOutlined {
			fill = kit.Lerp(th.Field, th.Selection, hv)
		}
		kit.RRect(gtx, r, radius, fill)

		if th.SearchOutlined {
			kit.Border(gtx, r, radius, 1, kit.Lerp(th.FieldLine, th.TextFaint, hv))
		}

		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return icons.Search.Layout(gtx, 16, th.TextMuted) }),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx C) D {
					gtx.Constraints.Min.Y = h
					return layout.W.Layout(gtx, func(gtx C) D {
						return k.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 1}, "Search…")
					})
				}),
				layout.Rigid(func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, keys.Label("Ctrl+Shift+P"))
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return D{Size: size}
	})
}

func (c *chrome) windowButton(a *App, gtx C, clk *widget.Clickable, ic *icons.Icon, isClose bool) D {
	th := a.th()

	return clk.Layout(gtx, func(gtx C) D {
		size := image.Pt(gtx.Dp(windowButtonWidth), gtx.Dp(32))
		r := image.Rectangle{Max: size}
		radius := gtx.Dp(th.RadiusSmall)
		fg := th.TextMuted

		switch {
		case isClose && clk.Hovered():
			kit.RRect(gtx, r, radius, closeHover)
			fg = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
		case clk.Hovered():
			kit.RRect(gtx, r, radius, th.Hover)
			fg = th.Text
		}

		gtx.Constraints = layout.Exact(size)
		layout.Center.Layout(gtx, func(gtx C) D { return ic.Layout(gtx, 16, fg) })
		return D{Size: size}
	})
}

func (a *App) trafficLights() bool {
	return titlebar.Native && !a.fullscreen
}

func (a *App) trafficLightsGap(gtx C) D {
	if !a.trafficLights() {
		return D{}
	}

	return D{Size: image.Pt(gtx.Dp(titlebar.Width), 0)}
}

func (c *chrome) windowControls(a *App, gtx C) D {
	if titlebar.Native {
		return D{}
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			dims := c.windowButton(a, gtx, &c.minimize, icons.Minimize, false)
			c.buttonTip(a, gtx, &c.minimize, dims.Size, "Minimize", "", tipBelowEnd)
			return dims
		}),
		layout.Rigid(func(gtx C) D {
			ic := icons.Maximize

			if a.maximized {
				ic = icons.Restore
			}

			dims := c.windowButton(a, gtx, &c.maximize, ic, false)
			c.buttonTip(a, gtx, &c.maximize, dims.Size, maximizeLabel(a.maximized), "", tipBelowEnd)
			return dims
		}),
		layout.Rigid(func(gtx C) D {
			dims := c.windowButton(a, gtx, &c.close, icons.WindowClose, true)
			c.buttonTip(a, gtx, &c.close, dims.Size, "Close", "", tipBelowEnd)
			return dims
		}),
	)
}

func (c *chrome) main(a *App, gtx C) D {
	size := gtx.Constraints.Max
	hh := gtx.Dp(headerHeight)

	rec := op.Record(gtx.Ops)
	hg := gtx
	hg.Constraints = layout.Exact(image.Pt(size.X, hh))
	c.header(a, hg)
	header := rec.Stop()

	off := op.Offset(image.Pt(0, hh)).Push(gtx.Ops)
	bg := gtx
	bg.Constraints = layout.Exact(image.Pt(size.X, size.Y-hh))
	layout.Flex{}.Layout(bg,
		layout.Flexed(1, func(gtx C) D {
			in := layout.Inset{Bottom: cardMargin, Right: cardMargin}

			if a.tools.open[base.Right] >= 0 {
				in.Right = 0
			}

			return dockInset(a, in).Layout(gtx, func(gtx C) D { return c.card(a, gtx) })
		}),
		layout.Rigid(func(gtx C) D { return a.tools.panel(a, gtx, base.Right) }),
	)
	off.Pop()

	header.Add(gtx.Ops)
	return D{Size: size}
}

func dockInset(a *App, inset layout.Inset) layout.Inset {
	if a.th().Chrome.Docked {
		return layout.Inset{}
	}

	return inset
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

type tipPlacement int

const (
	tipRight tipPlacement = iota
	tipBelowStart
	tipBelowEnd
)

type tooltipState struct {
	label string
	since time.Time
	seen  time.Time
	show  kit.Anim
}

const (
	tooltipDelay      = 350 * time.Millisecond
	tooltipGap        = 120 * time.Millisecond
	tooltipMaxWidth   = unit.Dp(280)
	tooltipMaxHeight  = unit.Dp(40)
	tooltipArrow      = unit.Dp(5)
	tooltipSlide      = unit.Dp(6)
	toolShortcutCount = 6
	settingsShortcut  = "Ctrl+Alt+S"
)

func (c *chrome) buttonTip(a *App, gtx C, clk *widget.Clickable, size image.Point, label, shortcut string, place tipPlacement) {
	if clk.Hovered() {
		c.placeTooltip(a, gtx, size, label, shortcut, place)
	}
}

func maximizeLabel(maximized bool) string {
	if maximized {
		return "Restore"
	}

	return "Maximize"
}

func toolShortcut(index int) string {
	if index < 0 || index >= toolShortcutCount {
		return ""
	}

	return "Alt+" + strconv.Itoa(index+1)
}
