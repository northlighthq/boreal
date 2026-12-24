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

func (dialog *Dialog) sidebar(app base.Host, gtx Context) Dimensions {
	ui := app.Kit()
	th := ui.Th
	width := gtx.Dp(sidebarWidth)

	if dialog.compact {
		width = gtx.Dp(compactNavWidth)
	}

	gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width

	var children []layout.FlexChild

	for gi, settingsGroup := range settingsGroups {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			top := unit.Dp(18)

			if gi == 0 {
				top = 0
			}

			if dialog.compact {
				return Dimensions{Size: image.Pt(width, gtx.Dp(top/2))}
			}

			return layout.Inset{Top: top, Left: 10, Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Weight: font.Medium}, settingsGroup.title)
			})
		}))

		for _, page := range settingsGroup.pages {
			children = append(children, layout.Rigid(func(gtx Context) Dimensions { return dialog.navItem(app, gtx, page, width) }))
		}
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (dialog *Dialog) navItem(app base.Host, gtx Context, index, width int) Dimensions {
	ui := app.Kit()
	th := ui.Th
	pg := settingsPages[index]
	on := dialog.page == index

	return dialog.pages[index].Layout(gtx, func(gtx Context) Dimensions {
		size := image.Pt(width, gtx.Dp(navRowHeight))

		switch {
		case on:
			kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.RadiusSmall), th.Selection)
		case dialog.pages[index].Hovered():
			kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.RadiusSmall), th.Hover)
		}

		gtx.Constraints = layout.Exact(size)

		if dialog.compact {
			tint := th.TextFaint

			if on {
				tint = th.Accent
			}

			layout.Center.Layout(gtx, func(gtx Context) Dimensions { return pg.icon.Layout(gtx, 16, tint) })
			kit.Cursor(gtx, size, pointer.CursorPointer)
			return Dimensions{Size: size}
		}

		layout.Inset{Left: 10}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					tint := th.TextFaint

					if on {
						tint = th.Accent
					}

					return pg.icon.Layout(gtx, 16, tint)
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Rigid(func(gtx Context) Dimensions {
					gtx.Constraints.Min.Y = size.Y
					return layout.W.Layout(gtx, func(gtx Context) Dimensions {
						tint := th.TextMuted

						if on {
							tint = th.Text
						}

						return ui.Label(gtx, kit.TextStyle{Color: tint}, pg.title)
					})
				}),
			)
		})
		kit.Cursor(gtx, size, pointer.CursorPointer)
		return Dimensions{Size: size}
	})
}

func (dialog *Dialog) content(app base.Host, gtx Context) Dimensions {
	section := page{ui: app.Kit()}
	var children []layout.FlexChild

	switch dialog.page {
	case pageProfile:
		children = dialog.profilePage(app, section)
	case pageAppearance:
		children = dialog.appearancePage(app, section)
	case pageTerminal:
		children = dialog.terminalPage(app, section)
	case pageTriggers:
		children = append([]layout.FlexChild{section.header(settingsPages[pageTriggers].title)}, dialog.triggersPage(app, gtx)...)
	case pageShortcuts:
		children = dialog.shortcutsPage(section)
	case pageSSH:
		children = dialog.sshPage(section, gtx.Now)
	case pageSecurity:
		children = dialog.securityPage(app, section)
	case pageMCP:
		children = dialog.mcpPage(app, section)
	case pageData:
		children = dialog.dataPage(app, section)
	case pageAbout:
		children = append([]layout.FlexChild{section.header(settingsPages[pageAbout].title)}, dialog.aboutPage(app, section)...)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (dialog *Dialog) appearancePage(app base.Host, page page) []layout.FlexChild {
	glass := backdrop.Supported() && backdropKinds[dialog.backdrop.Value] != config.BackdropNone

	window := []layout.Widget{
		page.item("Density", "How much room rows and panels take.", page.segmented(&dialog.density, []string{"Compact", "Normal", "Comfortable"})),
		page.item("Corners", "", page.segmented(&dialog.corners, []string{"Sharp", "Normal", "Round"})),
		page.item("App icon", "In the taskbar and Alt+Tab.", page.segmented(&dialog.appIcon, []string{"Dark", "Light"})),
	}

	if backdrop.Supported() {
		window = append(window, page.item("Background", "Let the desktop show through, blurred, behind the app.", page.segmented(&dialog.backdrop, []string{"Solid", "Mica", "Acrylic"})))
	}

	if glass {
		window = append(window, page.item("Frame opacity", "Sidebar, icon bar and tab bar.", dialog.slider(page, &dialog.frameOpacity, percentSlider)))
	}

	terminal := []layout.Widget{
		page.item("Font", "", page.choose(&dialog.termFont, dialog.fontNames)),
		page.item("Size", "", dialog.slider(page, &dialog.fontSize, fontSizeSlider)),
		page.item("Line height", "", dialog.slider(page, &dialog.lineHeight, lineHeightSlider)),
		page.item("Ligatures", "Join character pairs like -> and != in fonts that support it.", page.toggle(&dialog.ligs)),
		page.item("Color scheme", "The theme's palette, a classic scheme or one you imported.", nil),
		dialog.schemeGrid(page),
		dialog.schemeTools(page),
	}

	terminal = append(terminal, dialog.termImageRows(page)...)

	if glass {
		terminal = append(terminal, page.item("Terminal opacity", "100 % keeps the terminal solid. Lower it to see the blur behind the text.", dialog.slider(page, &dialog.termOpacity, percentSlider)))
	}

	terminal = append(terminal,
		page.item("Cursor", "", page.segmented(&dialog.cur, []string{"Block", "Bar", "Underline"})),
		page.item("Blinking cursor", "", page.toggle(&dialog.blink)),
	)

	hosts := []layout.Widget{
		page.item("Icons", "Show each host's operating system, or a terminal icon for all of them.", page.segmented(&dialog.hostIcon, []string{"Operating system", "Terminal"})),
	}

	if hostIconModes[dialog.hostIcon.Value] == config.HostIconsOS {
		hosts = append(hosts, page.item("Icon colors", "", page.segmented(&dialog.hostTint, []string{"Color", "Monochrome"})))
	}

	hosts = append(hosts, page.item("Hide IP addresses", "Blur addresses on screen, for screenshots and streaming.", page.toggle(&dialog.hideIPs)))

	return []layout.FlexChild{
		page.group("Theme",
			page.item("Theme", "Colors for the whole app.", page.choose(&dialog.theme, theme.Labels)),
			page.item("Accent color", "Buttons, switches and the active item.", func(gtx Context) Dimensions { return dialog.swatches(app, gtx) }),
		),
		page.group("Window", window...),
		page.group("Terminal", terminal...),
		page.group("Tabs",
			page.item("Style", "", page.segmented(&dialog.tabStyle, []string{"Classic", "Pill", "Underline"})),
			page.item("Icons", "Show the host or shell icon in each tab.", page.toggle(&dialog.tabIcons)),
			page.item("Activity", "Brighten a background tab when its terminal prints something new.", page.toggle(&dialog.tabActivity)),
		),
		page.group("Hosts", hosts...),
	}
}

func (dialog *Dialog) terminalPage(app base.Host, page page) []layout.FlexChild {
	names := make([]string, len(app.Profiles()))

	for index, pr := range app.Profiles() {
		names[index] = pr.Name
	}

	return []layout.FlexChild{
		page.header(settingsPages[pageTerminal].title),
		page.group("Shell",
			page.item("Default shell", keys.Label("Opens with Ctrl+Shift+T and the + button."), page.choose(&dialog.shell, names)),
			page.item("Reopen tabs on start", "Bring back the tabs and panes from last time.", page.toggle(&dialog.restore)),
		),
		page.group("Output",
			page.item("Highlight", "Color IPs, URLs, paths, dates and errors.", page.toggle(&dialog.hl)),
			page.item("Scrollback", "Lines kept above the screen.", dialog.slider(page, &dialog.scrollback, scrollbackSlider)),
		),
		page.group("Clipboard",
			page.item("Copy on select", "Copy text as soon as you select it.", page.toggle(&dialog.copySel)),
			page.item("Programs can copy", "When a program in the terminal asks to set the clipboard.", page.segmented(&dialog.clip, []string{"Ask", "Allow", "Block"})),
		),
		page.group("Broadcast",
			page.item("Leave out", "Hosts with these tags start excluded when you type into every pane. Click a pane's label to include it anyway.", page.field(&dialog.skipTags, "prod, production", wideField)),
		),
	}
}

func (dialog *Dialog) agentStatus(now time.Time) string {
	if now.Sub(dialog.agentAt) < agentRefresh && dialog.agent != "" {
		return dialog.agent
	}

	dialog.agent, dialog.agentAt = "Not detected. Start the “OpenSSH Authentication Agent” service, Pageant, 1Password or Bitwarden.", now

	if path, ok := sshx.AgentPath(""); ok {
		dialog.agent = "Found " + sshx.AgentName(path) + "."
	}

	return dialog.agent
}

func (dialog *Dialog) sshPage(page page, now time.Time) []layout.FlexChild {
	agent := dialog.agentStatus(now)

	children := []layout.FlexChild{
		page.header(settingsPages[pageSSH].title),
		page.group("Connections",
			page.item("Keep-alive", "Seconds between keep-alive messages, so idle sessions stay open. 0 turns them off.", page.field(&dialog.keepAlive, "30", fieldWidth)),
			page.item("Confirm on quit", "Ask before closing Windgate while SSH sessions or tunnels are open.", page.toggle(&dialog.confirm)),
			page.item("SSH agent", agent, nil),
		),
		page.group("Files",
			page.item("Open SFTP on connect", "Show the server's files when you connect to a host. Each host can choose otherwise in its options.", page.toggle(&dialog.sftpOpen)),
			page.item("Upload animation", "How a file looks in the list while it goes up.", page.choose(&dialog.uploadEffect, effectLabels())),
			page.block(func(gtx Context) Dimensions { return dialog.effectPreview(page.ui, gtx) }),
		),
		page.group("Known hosts",
			page.item("Read known_hosts", "Trust servers already in ~/.ssh/known_hosts and respect its @revoked lines.", page.toggle(&dialog.sec.readKnown)),
			page.item("Write known_hosts", "Add the server keys you accept to ~/.ssh/known_hosts too.", page.toggle(&dialog.sec.writeKnown)),
		),
	}

	if urlhandler.Supported {
		children = append(children, page.group("Links",
			page.item("Open ssh:// links", "ssh:// and sftp:// links open in Windgate. "+urlhandler.Hint, page.toggle(&dialog.links)),
		))
	}

	return children
}

func (dialog *Dialog) shortcutsPage(page page) []layout.FlexChild {
	ui := page.ui
	th := ui.Th
	rows := make([]layout.Widget, len(keymap))

	for index, km := range keymap {
		rows[index] = page.item(km[0], "", func(gtx Context) Dimensions {
			return ui.Badge(gtx, keys.Label(km[1]), th.TextMuted)
		})
	}

	return []layout.FlexChild{page.header(settingsPages[pageShortcuts].title), page.group("", rows...)}
}
