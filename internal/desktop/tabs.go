package desktop

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/session"
)

const (
	tabHeight       = unit.Dp(36)
	tabInfoW        = unit.Dp(320)
	stripScrollStep = unit.Dp(48)
	stripScrollMax  = 1 << 20
)

type tabStrip struct {
	over     bool
	scrolled bool
	wheel    float32
	first    int
	held     int
	width    int
	seen     *Tab
}

func (chrome *chrome) tabStrip(app *App, gtx Context) Dimensions {
	ui := app.kit
	th := app.th()
	chrome.handleTabMenu(app)
	app.markSeenTabs(gtx.Now)

	if chrome.newTab.Clicked(gtx) {
		app.NewLocalTab(app.DefaultProfile())
	}

	chrome.handleNewTabMenu(app, gtx)

	if index, ok := chrome.tabMenu.Chosen(); ok && index < len(chrome.hiddenTabs) {
		app.ws.show(chrome.hiddenTabs[index])
	}

	tabs := app.ws.tabs
	height := gtx.Constraints.Max.Y
	plus := gtx.Dp(28) + gtx.Dp(6)
	more := gtx.Dp(48)
	avail := gtx.Constraints.Max.X - plus
	minW, maxW := gtx.Dp(tabMinWidth), gtx.Dp(tabMaxWidth)

	chipW := app.settingsChipWidth(gtx, maxW)
	avail -= chipW

	count := len(tabs)
	fit := count

	if count*minW > avail {
		fit = max(1, (avail-more)/minW)
	}

	width := maxW

	if fit > 0 {
		width = min(maxW, (avail-b2i(fit < count)*more)/fit)
	}

	chrome.stripEvents(gtx, width, count-fit)
	width = chrome.holdWidth(app, width)
	first := chrome.tabWindow(app, count, fit)
	visible := make([]int, 0, fit)

	for index := first; index < count && len(visible) < fit; index++ {
		visible = append(visible, index)
	}

	shown := map[int]bool{}

	for _, index := range visible {
		shown[index] = true
	}

	chrome.hiddenTabs = chrome.hiddenTabs[:0]

	for index, tab := range tabs {
		if !shown[index] && !tab.closing {
			chrome.hiddenTabs = append(chrome.hiddenTabs, index)
		}

		if !shown[index] && tab.closing {
			tab.vanished = true
		}
	}

	if current := app.ws.current(); current != nil {
		chrome.tabEvents(app, gtx, current, width)
	}

	chrome.settingsEvents(app, gtx, chipW)
	slot := app.settingsSlot()
	chipX := -1
	x := 0
	pos := map[int][2]int{}

	for _, index := range visible {
		if chipW > 0 && chipX < 0 && index >= slot {
			chipX, x = x, x+chipW
		}

		tab := tabs[index]
		value := tab.appear.Animate(gtx, 1, kit.Slow)

		if tab.closing {
			if value = tab.vanish.Leave(gtx, 0, kit.Slow); value <= 0.001 {
				tab.vanished = true
				continue
			}
		}

		pos[index] = [2]int{x, int(float32(width) * value)}
		x += pos[index][1]
	}

	if chipW > 0 && chipX < 0 {
		chipX, x = x, x+chipW
	}

	chrome.stripSpan = x
	chrome.settingsX, chrome.settingsW = chipX, chipW
	chrome.tabPos = map[*Tab][2]int{}

	for index, place := range pos {
		chrome.tabPos[tabs[index]] = place
	}

	place, ok := pos[app.activeTerminalTab()]

	if app.showingSettings() {
		place, ok = [2]int{chrome.slideX(app, gtx, &app.settingsTab.track, chipX, chipW), chipW}, true
	}

	follow := kit.Normal

	if !ok && chipW > 0 && app.settingsTab.closing && app.settingsTab.lit {
		place, ok = [2]int{chipX, chipW}, true
		follow = 0
	}

	if ok {
		ax := int(ui.Animated(gtx, kit.Key(&chrome.tabPos, 0), float32(place[0]), follow))

		if current := app.ws.current(); !app.showingSettings() && current != nil && current.track.dragging {
			ax = chrome.tabX(app, gtx, current, place[0], place[1])
			ui.Animated(gtx, kit.Key(&chrome.tabPos, 0), float32(ax), 0)
		}

		if app.showingSettings() && app.settingsTab.track.dragging {
			ax = place[0]
			ui.Animated(gtx, kit.Key(&chrome.tabPos, 0), float32(ax), 0)
		}

		aw := int(ui.Animated(gtx, kit.Key(&chrome.tabPos, 1), float32(place[1]), follow))
		th0 := gtx.Dp(tabHeight)
		st := op.Offset(image.Pt(ax, height-th0)).Push(gtx.Ops)
		chrome.activeTab(app, gtx, ax, aw, th0)
		st.Pop()
	}

	for index, position := range visible {
		place, ok := pos[position]

		if !ok || position == app.activeTerminalTab() {
			continue
		}

		chrome.tab(app, gtx, position, place[0], place[1], false)
		next := -1

		if index+1 < len(visible) {
			next = visible[index+1]
		}

		if next != app.activeTerminalTab() && !tabs[position].row.Hovered() && (next < 0 || !tabs[next].row.Hovered()) {
			lh := gtx.Dp(16)
			top := height - gtx.Dp(tabHeight) + (gtx.Dp(tabHeight)-lh)/2
			kit.Rect(gtx, image.Rect(place[0]+place[1]-1, top, place[0]+place[1], top+lh), th.Divider)
		}
	}

	if place, ok := pos[app.activeTerminalTab()]; ok {
		chrome.tab(app, gtx, app.ws.active, place[0], place[1], true)
	}

	chrome.settingsTabChip(app, gtx, chrome.slideX(app, gtx, &app.settingsTab.track, chipX, chipW), chipW)

	top := height - gtx.Dp(tabHeight) + (gtx.Dp(tabHeight)-gtx.Dp(28))/2

	if len(chrome.hiddenTabs) > 0 {
		if chrome.moreTabs.Clicked(gtx) {
			items := make([]kit.MenuItem, len(chrome.hiddenTabs))

			for next, hiddenTab := range chrome.hiddenTabs {
				ic := icons.Terminal

				if tabs[hiddenTab].active.sess.Kind == session.SSH {
					ic = icons.Server
				}

				items[next] = kit.MenuItem{Label: tabs[hiddenTab].title(), Icon: ic}
			}

			chrome.tabMenu.Width = 240
			chrome.tabMenu.Open(items, image.Pt(x, top+gtx.Dp(32)))
		}

		st := op.Offset(image.Pt(x+gtx.Dp(2), top)).Push(gtx.Ops)
		dims := chrome.moreTabsButton(app, gtx, len(chrome.hiddenTabs))
		st.Pop()
		x += dims.Size.X + gtx.Dp(2)
	}

	ui.Menu(gtx, &chrome.tabMenu)
	ui.Menu(gtx, &chrome.tabCtx)

	st := op.Offset(image.Pt(x+gtx.Dp(4), top)).Push(gtx.Ops)
	plusDims := ui.IconButtonSized(gtx, &chrome.newTab, icons.PlusOutline, false, 28, 16, th.TextMuted)
	chrome.buttonTip(app, gtx, &chrome.newTab, plusDims.Size, "New terminal · right click for more", "Ctrl+Shift+T", kit.TipBelowStart)
	plusArea := clip.Rect{Max: plusDims.Size}.Push(gtx.Ops)
	plusPass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &chrome.newTabTag)
	plusPass.Pop()
	plusArea.Pop()
	st.Pop()
	chrome.newTabAt = image.Pt(x+gtx.Dp(4), top+gtx.Dp(32))
	ui.Menu(gtx, &chrome.newTabMenu)

	size := image.Pt(max(x+plus, gtx.Constraints.Max.X), height)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &chrome.strip)
	pass.Pop()
	area.Pop()

	return Dimensions{Size: size}
}

func (chrome *chrome) stripEvents(gtx Context, width, overflow int) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &chrome.strip,
			Kinds:   pointer.Enter | pointer.Leave | pointer.Move | pointer.Cancel | pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -stripScrollMax, Max: stripScrollMax},
			ScrollY: pointer.ScrollRange{Min: -stripScrollMax, Max: stripScrollMax},
		})

		if !ok {
			return
		}

		pointerEvent, ok := ev.(pointer.Event)

		if !ok {
			continue
		}

		switch pointerEvent.Kind {
		case pointer.Enter, pointer.Move:
			chrome.strip.over = true
		case pointer.Leave, pointer.Cancel:
			chrome.strip.over = false
		case pointer.Scroll:
			chrome.scrollTabs(pointerEvent.Scroll.X+pointerEvent.Scroll.Y, float32(gtx.Dp(stripScrollStep)), overflow)
		}
	}
}

func (chrome *chrome) scrollTabs(delta, step float32, overflow int) {
	if overflow <= 0 {
		chrome.strip.wheel = 0
		return
	}

	chrome.strip.wheel += delta
	steps := int(chrome.strip.wheel / step)

	if steps == 0 {
		return
	}

	chrome.strip.wheel -= float32(steps) * step
	chrome.strip.first = min(max(chrome.strip.first+steps, 0), overflow)
	chrome.strip.scrolled = true
}

func (chrome *chrome) tabWindow(app *App, count, fit int) int {
	if tab := app.ws.current(); tab != chrome.strip.seen {
		chrome.strip.seen = tab
		chrome.strip.scrolled = false
	}

	if act := app.ws.active; !chrome.strip.scrolled && act >= 0 {
		chrome.strip.first = min(chrome.strip.first, act)
		chrome.strip.first = max(chrome.strip.first, act-fit+1)
	}

	chrome.strip.first = min(max(chrome.strip.first, 0), max(count-fit, 0))
	return chrome.strip.first
}

func (chrome *chrome) holdWidth(app *App, width int) int {
	switch {
	case !chrome.strip.over:
		chrome.strip.held = 0
	case chrome.strip.held == 0 && app.ws.closingTabs():
		chrome.strip.held = chrome.strip.width
	}

	if chrome.strip.held > 0 {
		return min(width, chrome.strip.held)
	}

	chrome.strip.width = width
	return width
}

func (chrome *chrome) moreTabsButton(app *App, gtx Context, hidden int) Dimensions {
	ui := app.kit
	th := app.th()
	return chrome.moreTabs.Layout(gtx, func(gtx Context) Dimensions {
		hv := ui.Hover(gtx, kit.Key(&chrome.moreTabs, 0), chrome.moreTabs.Hovered())
		size := image.Pt(gtx.Dp(44), gtx.Dp(28))
		bg := kit.Lerp(kit.Fade(th.Hover, hv*2), th.Selection, kit.B2F(chrome.tabMenu.IsOpen()))

		if bg.A > 0 {
			kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.RadiusSmall), bg)
		}

		gtx.Constraints = layout.Exact(size)
		layout.Center.Layout(gtx, func(gtx Context) Dimensions {
			fg := kit.Lerp(th.TextMuted, th.Text, hv)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: fg}, strconv.Itoa(hidden))
				}),
				layout.Rigid(kit.Gap(2)),
				layout.Rigid(func(gtx Context) Dimensions { return icons.ExpandMore.Layout(gtx, 14, fg) }),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})
}

func b2i(enabled bool) int {
	if enabled {
		return 1
	}

	return 0
}

func (chrome *chrome) tab(app *App, gtx Context, index, x, width int, active bool) {
	ui := app.kit
	th := app.th()
	tab := app.ws.tabs[index]
	chrome.tabEvents(app, gtx, tab, width)
	x = chrome.tabX(app, gtx, tab, x, width)

	th0 := gtx.Dp(tabHeight)
	y := gtx.Constraints.Max.Y - th0
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	size := image.Pt(width, th0)

	hv := ui.Hover(gtx, kit.Key(&tab.row, 9), tab.row.Hovered())

	value := tab.appear.Animate(gtx, 1, kit.Slow)

	if tab.closing {
		value = min(value, tab.vanish.Leave(gtx, 0, kit.Slow))
	}

	if value <= 0.01 {
		return
	}

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	switch {
	case !active && hv > 0:
		area := image.Rect(gtx.Dp(3), gtx.Dp(4), width-gtx.Dp(3), th0-gtx.Dp(4))
		kit.RRect(gtx, area, gtx.Dp(th.RadiusSmall), kit.Fade(th.Hover, hv*2))
	}

	if app.tabProtected(tab) {
		bar := gtx.Dp(2)
		pad := gtx.Dp(8)
		kit.RRect(gtx, image.Rect(pad, 0, width-pad, bar), bar/2, th.Danger)
	}

	title := tab.title()

	if count := len(tab.root.panes(nil)); count > 1 {
		title += " (" + strconv.Itoa(count) + ")"
	}

	unread := chrome.tabUnread(app, gtx, tab)
	fg := kit.Lerp(kit.Lerp(th.TextMuted, th.Text, max(hv, unread)), th.Text, kit.B2F(active))
	fg = kit.Fade(fg, value*value)

	tab.row.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints = layout.Exact(size)
		layout.Inset{Left: 12, Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return chrome.tabIcon(app, gtx, tab, fg) }),
				layout.Rigid(func(gtx Context) Dimensions {
					if !app.settings.TabIcons && !chrome.tabBusy(tab) && !app.waiting(tab) {
						return Dimensions{}
					}

					return kit.Gap(8)(gtx)
				}),
				layout.Flexed(1, func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = th0
					return layout.W.Layout(gtx, func(gtx Context) Dimensions {
						if chrome.renaming == tab {
							return chrome.renameField(app, gtx, tab)
						}

						return ui.Label(gtx, kit.TextStyle{Color: fg, MaxLines: 1}, title)
					})
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					sz := image.Pt(gtx.Dp(22), gtx.Dp(22))

					if tab.closing || !(active || tab.row.Hovered() || tab.close.Hovered()) {
						return Dimensions{Size: sz}
					}

					return ui.IconButtonSized(gtx, &tab.close, icons.Close, false, 22, 13, th.TextMuted)
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})

	chrome.trackTab(gtx, tab, x, size)
}

func (chrome *chrome) tabIcon(app *App, gtx Context, tab *Tab, fg color.NRGBA) Dimensions {
	th := app.th()
	px := gtx.Dp(16)
	sz := image.Pt(px, px)
	st, _ := tab.active.sess.State()
	ssh := tab.active.sess.Kind == session.SSH

	if app.waiting(tab) {
		pulse := 0.55 + 0.45*float32(math.Cos(float64(gtx.Now.UnixMilli()%1400)/1400*2*math.Pi))
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(50 * time.Millisecond)})
		return icons.Lock.Layout(gtx, 16, kit.Fade(th.Accent, pulse))
	}

	switch {
	case ssh && st == session.Connecting:
		spinner(gtx, px, fg, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
		return Dimensions{Size: sz}
	case ssh && st == session.Failed:
		gtx.Constraints = layout.Exact(sz)
		layout.Center.Layout(gtx, func(gtx Context) Dimensions { return kit.Dot(gtx, th.Danger, 8) })
		return Dimensions{Size: sz}
	}

	if !app.settings.TabIcons {
		return Dimensions{}
	}

	if tab.active.sess.Kind == session.SSH {
		return icons.Server.Layout(gtx, 16, fg)
	}

	return icons.Terminal.Layout(gtx, 16, fg)
}

func (app *App) waiting(tab *Tab) bool {
	for _, pane := range tab.root.panes(nil) {
		if pane.asker != nil && app.prompts.find(pane.asker) != nil {
			return true
		}
	}

	return false
}

func (chrome *chrome) tabBusy(tab *Tab) bool {
	st, _ := tab.active.sess.State()
	return tab.active.sess.Kind == session.SSH && (st == session.Connecting || st == session.Failed)
}

func (chrome *chrome) activeTab(app *App, gtx Context, x, width, height int) {
	if width < gtx.Dp(24) {
		return
	}

	th := app.th()

	switch app.settings.TabStyle {
	case "pill":
		in := gtx.Dp(4)
		kit.RRect(gtx, image.Rect(gtx.Dp(2), in, width-gtx.Dp(2), height-in), (height-2*in)/2, th.Selection)
	case "underline":
		bar := gtx.Dp(2)
		pad := gtx.Dp(10)
		kit.RRect(gtx, image.Rect(pad, height-bar-gtx.Dp(2), width-pad, height-gtx.Dp(2)), bar/2, th.Accent)
	default:
		if th.Chrome.Docked {
			radius := gtx.Dp(th.Radius)
			tab := clip.RRect{Rect: image.Rect(0, 0, width, height+gtx.Dp(dockLine)), NW: radius, NE: radius}
			fill := th.Editor

			if app.showingTerminal() {
				fill = th.Background
				chrome.paintTabImage(app, gtx, tab, x, height)
			}

			paint.FillShape(gtx.Ops, fill, tab.Op(gtx.Ops))
			outline := clip.Rect(image.Rect(-radius, -radius, width+radius, height)).Push(gtx.Ops)
			paint.FillShape(gtx.Ops, th.Divider, clip.Stroke{Path: tab.Path(gtx.Ops), Width: float32(gtx.Dp(dockLine))}.Op())
			outline.Pop()
			return
		}

		paint.FillShape(gtx.Ops, th.Editor, clip.Outline{Path: tabShape(gtx, image.Pt(width, height+1))}.Op())
	}
}

func (chrome *chrome) paintTabImage(app *App, gtx Context, tab clip.RRect, x, height int) {
	if !app.termImage.loaded || chrome.sheetSize == (image.Point{}) {
		return
	}

	defer tab.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(-(chrome.stripX + x), height)).Push(gtx.Ops).Pop()
	app.paintTermImage(gtx, chrome.sheetSize, gtx.Dp(headerHeight))
}

func spinner(gtx Context, px int, tint color.NRGBA, now time.Time) {
	scale := float32(px)
	center := f32.Pt(scale/2, scale/2)
	radius := scale * 0.38
	turn := float64(now.UnixMilli()%900) / 900 * 2 * math.Pi
	start := f32.Pt(center.X+radius*float32(math.Cos(turn)), center.Y+radius*float32(math.Sin(turn)))

	track := clip.Ellipse{Min: image.Pt(int(center.X-radius), int(center.Y-radius)), Max: image.Pt(int(center.X+radius), int(center.Y+radius))}
	paint.FillShape(gtx.Ops, kit.Fade(tint, 0.2), clip.Stroke{Path: track.Path(gtx.Ops), Width: max(scale/9, 1.5)}.Op())

	var outline clip.Path
	outline.Begin(gtx.Ops)
	outline.MoveTo(start)
	outline.Arc(center.Sub(start), center.Sub(start), 1.5*math.Pi)
	paint.FillShape(gtx.Ops, tint, clip.Stroke{Path: outline.End(), Width: max(scale/9, 1.5)}.Op())
}

func tabShape(gtx Context, size image.Point) clip.PathSpec {
	width, height := float32(size.X), float32(size.Y)
	radius := float32(gtx.Dp(9))
	fraction := float32(gtx.Dp(7))
	var outline clip.Path
	outline.Begin(gtx.Ops)
	outline.MoveTo(f32.Pt(-fraction, height))
	outline.QuadTo(f32.Pt(0, height), f32.Pt(0, height-fraction))
	outline.LineTo(f32.Pt(0, radius))
	outline.QuadTo(f32.Pt(0, 0), f32.Pt(radius, 0))
	outline.LineTo(f32.Pt(width-radius, 0))
	outline.QuadTo(f32.Pt(width, 0), f32.Pt(width, radius))
	outline.LineTo(f32.Pt(width, height-fraction))
	outline.QuadTo(f32.Pt(width, height), f32.Pt(width+fraction, height))
	outline.Close()
	return outline.End()
}
