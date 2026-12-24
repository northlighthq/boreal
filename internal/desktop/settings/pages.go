package settings

import (
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/backdrop"
	"github.com/northlighthq/windgate/internal/platform/urlhandler"
)

const (
	pageProfile = iota
	pageAppearance
	pageTerminal
	pageTriggers
	pageShortcuts
	pageSSH
	pageSecurity
	pageMCP
	pageData
	pageAbout
)

const (
	sidebarWidth     = unit.Dp(196)
	compactNavWidth  = unit.Dp(36)
	compactNavGap    = unit.Dp(16)
	compactPageWidth = unit.Dp(720)
	navRowHeight     = unit.Dp(32)
	agentRefresh     = 3 * time.Second
)

var settingsPages = []struct {
	title string
	icon  *icons.Icon
}{
	pageProfile:    {"Profile", icons.LucideUser},
	pageAppearance: {"Appearance", icons.Palette},
	pageTerminal:   {"Terminal", icons.Terminal},
	pageTriggers:   {"Triggers", icons.LucideBell},
	pageShortcuts:  {"Keyboard shortcuts", icons.Keyboard},
	pageSSH:        {"SSH", icons.LucideCable},
	pageSecurity:   {"Security", icons.ShieldPlain},
	pageMCP:        {"MCP", icons.Sparkles},
	pageData:       {"Data", icons.Disk},
	pageAbout:      {"About", icons.Info},
}

var settingsGroups = []struct {
	title string
	pages []int
}{
	{"Account", []int{pageProfile}},
	{"General", []int{pageAppearance, pageTerminal, pageTriggers, pageShortcuts}},
	{"SSH and security", []int{pageSSH, pageSecurity, pageMCP}},
	{"Windgate", []int{pageData, pageAbout}},
}

func (d *Dialog) sidebar(a base.Host, gtx C) D {
	k := a.Kit()
	th := k.Th
	w := gtx.Dp(sidebarWidth)

	if d.compact {
		w = gtx.Dp(compactNavWidth)
	}

	gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w

	var children []layout.FlexChild

	for gi, g := range settingsGroups {
		children = append(children, layout.Rigid(func(gtx C) D {
			top := unit.Dp(18)

			if gi == 0 {
				top = 0
			}

			if d.compact {
				return D{Size: image.Pt(w, gtx.Dp(top/2))}
			}

			return layout.Inset{Top: top, Left: 10, Bottom: 6}.Layout(gtx, func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Weight: font.Medium}, g.title)
			})
		}))

		for _, i := range g.pages {
			children = append(children, layout.Rigid(func(gtx C) D { return d.navItem(a, gtx, i, w) }))
		}
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (d *Dialog) navItem(a base.Host, gtx C, i, w int) D {
	k := a.Kit()
	th := k.Th
	pg := settingsPages[i]
	on := d.page == i

	return d.pages[i].Layout(gtx, func(gtx C) D {
		size := image.Pt(w, gtx.Dp(navRowHeight))

		switch {
		case on:
			kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.RadiusSmall), th.Selection)
		case d.pages[i].Hovered():
			kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.RadiusSmall), th.Hover)
		}

		gtx.Constraints = layout.Exact(size)

		if d.compact {
			c := th.TextFaint

			if on {
				c = th.Accent
			}

			layout.Center.Layout(gtx, func(gtx C) D { return pg.icon.Layout(gtx, 16, c) })
			kit.Cursor(gtx, size, pointer.CursorPointer)
			return D{Size: size}
		}

		layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					c := th.TextFaint

					if on {
						c = th.Accent
					}

					return pg.icon.Layout(gtx, 16, c)
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.Y = size.Y
					return layout.W.Layout(gtx, func(gtx C) D {
						c := th.TextMuted

						if on {
							c = th.Text
						}

						return k.Label(gtx, kit.TextStyle{Color: c}, pg.title)
					})
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return D{Size: size}
	})
}

func (d *Dialog) content(a base.Host, gtx C) D {
	p := page{k: a.Kit()}
	var children []layout.FlexChild

	switch d.page {
	case pageProfile:
		children = d.profilePage(a, p)
	case pageAppearance:
		children = d.appearancePage(a, p)
	case pageTerminal:
		children = d.terminalPage(a, p)
	case pageTriggers:
		children = append([]layout.FlexChild{p.header(settingsPages[pageTriggers].title)}, d.triggersPage(a, gtx)...)
	case pageShortcuts:
		children = d.shortcutsPage(p)
	case pageSSH:
		children = d.sshPage(p, gtx.Now)
	case pageSecurity:
		children = d.securityPage(a, p)
	case pageMCP:
		children = d.mcpPage(a, p)
	case pageData:
		children = d.dataPage(a, p)
	case pageAbout:
		children = append([]layout.FlexChild{p.header(settingsPages[pageAbout].title)}, d.aboutPage(a, p)...)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (d *Dialog) appearancePage(a base.Host, p page) []layout.FlexChild {
	glass := backdrop.Supported() && backdropKinds[d.backdrop.Value] != config.BackdropNone

	window := []layout.Widget{
		p.item("Density", "How much room rows and panels take.", p.segmented(&d.density, []string{"Compact", "Normal", "Comfortable"})),
		p.item("Corners", "", p.segmented(&d.corners, []string{"Sharp", "Normal", "Round"})),
		p.item("App icon", "In the taskbar and Alt+Tab.", p.segmented(&d.appIcon, []string{"Dark", "Light"})),
	}

	if backdrop.Supported() {
		window = append(window, p.item("Background", "Let the desktop show through, blurred, behind the app.", p.segmented(&d.backdrop, []string{"Solid", "Mica", "Acrylic"})))
	}

	if glass {
		window = append(window, p.item("Frame opacity", "Sidebar, icon bar and tab bar.", d.slider(p, &d.frameOpacity, percentSlider)))
	}

	terminal := []layout.Widget{
		p.item("Font", "", p.choose(&d.termFont, d.fontNames)),
		p.item("Size", "", d.slider(p, &d.fontSize, fontSizeSlider)),
		p.item("Line height", "", d.slider(p, &d.lineHeight, lineHeightSlider)),
		p.item("Ligatures", "Join character pairs like -> and != in fonts that support it.", p.toggle(&d.ligs)),
		p.item("Color scheme", "The theme's palette, a classic scheme or one you imported.", nil),
		d.schemeGrid(p),
		d.schemeTools(p),
	}

	terminal = append(terminal, d.termImageRows(p)...)

	if glass {
		terminal = append(terminal, p.item("Terminal opacity", "100 % keeps the terminal solid. Lower it to see the blur behind the text.", d.slider(p, &d.termOpacity, percentSlider)))
	}

	terminal = append(terminal,
		p.item("Cursor", "", p.segmented(&d.cur, []string{"Block", "Bar", "Underline"})),
		p.item("Blinking cursor", "", p.toggle(&d.blink)),
	)

	hosts := []layout.Widget{
		p.item("Icons", "Show each host's operating system, or a terminal icon for all of them.", p.segmented(&d.hostIcon, []string{"Operating system", "Terminal"})),
	}

	if hostIconModes[d.hostIcon.Value] == config.HostIconsOS {
		hosts = append(hosts, p.item("Icon colors", "", p.segmented(&d.hostTint, []string{"Color", "Monochrome"})))
	}

	hosts = append(hosts, p.item("Hide IP addresses", "Blur addresses on screen, for screenshots and streaming.", p.toggle(&d.hideIPs)))

	return []layout.FlexChild{
		p.group("Theme",
			p.item("Theme", "Colors for the whole app.", p.choose(&d.theme, theme.Labels)),
			p.item("Accent color", "Buttons, switches and the active item.", func(gtx C) D { return d.swatches(a, gtx) }),
		),
		p.group("Window", window...),
		p.group("Terminal", terminal...),
		p.group("Tabs",
			p.item("Style", "", p.segmented(&d.tabStyle, []string{"Classic", "Pill", "Underline"})),
			p.item("Icons", "Show the host or shell icon in each tab.", p.toggle(&d.tabIcons)),
			p.item("Activity", "Brighten a background tab when its terminal prints something new.", p.toggle(&d.tabActivity)),
		),
		p.group("Hosts", hosts...),
	}
}

func (d *Dialog) terminalPage(a base.Host, p page) []layout.FlexChild {
	names := make([]string, len(a.Profiles()))

	for i, pr := range a.Profiles() {
		names[i] = pr.Name
	}

	return []layout.FlexChild{
		p.header(settingsPages[pageTerminal].title),
		p.group("Shell",
			p.item("Default shell", keys.Label("Opens with Ctrl+Shift+T and the + button."), p.choose(&d.shell, names)),
			p.item("Reopen tabs on start", "Bring back the tabs and panes from last time.", p.toggle(&d.restore)),
		),
		p.group("Output",
			p.item("Highlight", "Color IPs, URLs, paths, dates and errors.", p.toggle(&d.hl)),
			p.item("Scrollback", "Lines kept above the screen.", d.slider(p, &d.scrollback, scrollbackSlider)),
		),
		p.group("Clipboard",
			p.item("Copy on select", "Copy text as soon as you select it.", p.toggle(&d.copySel)),
			p.item("Programs can copy", "When a program in the terminal asks to set the clipboard.", p.segmented(&d.clip, []string{"Ask", "Allow", "Block"})),
		),
		p.group("Broadcast",
			p.item("Leave out", "Hosts with these tags start excluded when you type into every pane. Click a pane's label to include it anyway.", p.field(&d.skipTags, "prod, production", wideField)),
		),
	}
}

func (d *Dialog) agentStatus(now time.Time) string {
	if now.Sub(d.agentAt) < agentRefresh && d.agent != "" {
		return d.agent
	}

	d.agent, d.agentAt = "Not detected. Start the “OpenSSH Authentication Agent” service, Pageant, 1Password or Bitwarden.", now

	if path, ok := sshx.AgentPath(""); ok {
		d.agent = "Found " + sshx.AgentName(path) + "."
	}

	return d.agent
}

func (d *Dialog) sshPage(p page, now time.Time) []layout.FlexChild {
	agent := d.agentStatus(now)

	children := []layout.FlexChild{
		p.header(settingsPages[pageSSH].title),
		p.group("Connections",
			p.item("Keep-alive", "Seconds between keep-alive messages, so idle sessions stay open. 0 turns them off.", p.field(&d.keepAlive, "30", fieldWidth)),
			p.item("Confirm on quit", "Ask before closing Windgate while SSH sessions or tunnels are open.", p.toggle(&d.confirm)),
			p.item("SSH agent", agent, nil),
		),
		p.group("Files",
			p.item("Open SFTP on connect", "Show the server's files when you connect to a host. Each host can choose otherwise in its options.", p.toggle(&d.sftpOpen)),
			p.item("Upload animation", "How a file looks in the list while it goes up.", p.choose(&d.uploadEffect, effectLabels())),
			p.block(func(gtx C) D { return d.effectPreview(p.k, gtx) }),
		),
		p.group("Known hosts",
			p.item("Read known_hosts", "Trust servers already in ~/.ssh/known_hosts and respect its @revoked lines.", p.toggle(&d.sec.readKnown)),
			p.item("Write known_hosts", "Add the server keys you accept to ~/.ssh/known_hosts too.", p.toggle(&d.sec.writeKnown)),
		),
	}

	if urlhandler.Supported {
		children = append(children, p.group("Links",
			p.item("Open ssh:// links", "ssh:// and sftp:// links open in Windgate. "+urlhandler.Hint, p.toggle(&d.links)),
		))
	}

	return children
}

func (d *Dialog) shortcutsPage(p page) []layout.FlexChild {
	k := p.k
	th := k.Th
	rows := make([]layout.Widget, len(keymap))

	for i, km := range keymap {
		rows[i] = p.item(km[0], "", func(gtx C) D {
			return k.Badge(gtx, keys.Label(km[1]), th.TextMuted)
		})
	}

	return []layout.FlexChild{p.header(settingsPages[pageShortcuts].title), p.group("", rows...)}
}
