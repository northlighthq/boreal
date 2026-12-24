package settings

import (
	"image"
	"image/color"
	"slices"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/core/version"
	"github.com/windgatesh/windgate/internal/mobile/snippets"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const (
	minFont = 9
	maxFont = 24
)

type Root struct {
	app        ui.Host
	list       widget.List
	appearance widget.Clickable
	terminal   widget.Clickable
	security   widget.Clickable
	lockAfter  widget.Clickable
	snippets   widget.Clickable
	hideIPs    widget.Bool
	about      widget.Clickable
}

func NewRoot(app ui.Host) *Root {
	return &Root{app: app}
}

func (root *Root) Title() string { return "Settings" }

func (root *Root) Layout(gtx Context) Dimensions {
	toolkit := root.app.Kit()
	settings := root.app.Settings()
	root.hideIPs.Value = settings.HideAddresses

	if root.hideIPs.Update(gtx) {
		settings.HideAddresses = root.hideIPs.Value
		root.app.UpdateSettings(settings)
	}

	switch {
	case root.appearance.Clicked(gtx):
		root.app.Push(NewAppearance(root.app))
	case root.terminal.Clicked(gtx):
		root.app.Push(NewTerminal(root.app))
	case root.snippets.Clicked(gtx):
		root.app.Push(snippets.NewList(root.app))
	case root.security.Clicked(gtx):
		root.app.Push(NewSecurity(root.app))
	case root.lockAfter.Clicked(gtx):
		root.app.ShowSheet(root.lockSheet())
	case root.about.Clicked(gtx):
		root.app.Push(NewAbout(root.app))
	}

	themeLabel := theme.Labels[max(slices.Index(theme.Names, settings.Theme), 0)]
	lock := "Off"

	hasPassword := root.app.Vault().HasPassword()

	if hasPassword {
		lock = "On"
	}

	return ui.Page(gtx, &root.list,
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, &root.appearance, ui.RowOpts{Lead: tile(toolkit, icons.Tune), Title: "Appearance", Value: themeLabel, Chevron: true})
				},
				func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, &root.terminal, ui.RowOpts{Lead: tile(toolkit, icons.Terminal), Title: "Terminal", Value: strconv.Itoa(int(settings.FontSize)) + " pt", Chevron: true})
				},
				func(gtx Context) Dimensions {
					count := len(root.app.Data().Snippets)
					return ui.Row(gtx, toolkit, &root.snippets, ui.RowOpts{Lead: tile(toolkit, icons.Snippet), Title: "Snippets", Value: strconv.Itoa(count), Chevron: true})
				},
			)
		},
		func(gtx Context) Dimensions {
			rows := []ui.Widget{
				func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, &root.security, ui.RowOpts{Lead: tile(toolkit, icons.Lock), Title: "Master password", Value: lock, Chevron: true})
				},
			}

			if hasPassword {
				rows = append(rows, func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, &root.lockAfter, ui.RowOpts{Lead: tile(toolkit, icons.Clock), Title: "Lock when away", Value: lockLabel(settings.LockAfter), Chevron: true})
				})
			}

			rows = append(rows, func(gtx Context) Dimensions {
				return ui.Row(gtx, toolkit, nil, ui.RowOpts{
					Lead:     tile(toolkit, icons.VisibilityOff),
					Title:    "Hide IP addresses",
					Subtitle: "Masks addresses in host lists and titles",
					Trailing: func(gtx Context) Dimensions { return toolkit.Toggle(gtx, &root.hideIPs) },
				})
			})

			return ui.Section(gtx, toolkit, "Privacy", rows...)
		},
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, &root.about, ui.RowOpts{Lead: tile(toolkit, icons.Info), Title: "About Windgate", Value: version.Version, Chevron: true})
				},
			)
		},
	)
}

var lockChoices = []int{1, 5, 15, 60, 0}

func lockLabel(minutes int) string {
	switch {
	case minutes <= 0:
		return "Never"
	case minutes == 60:
		return "1 hour"
	case minutes == 1:
		return "1 minute"
	}

	return strconv.Itoa(minutes) + " minutes"
}

func (root *Root) lockSheet() *ui.Sheet {
	current := root.app.Settings().LockAfter
	items := make([]ui.SheetItem, len(lockChoices))

	for index, lockChoice := range lockChoices {
		ic := icons.Clock

		if lockChoice == current || (lockChoice == 0 && current < 0) {
			ic = icons.Check
		}

		items[index] = ui.SheetItem{Icon: ic, Label: lockLabel(lockChoice), Do: func() {
			settings := root.app.Settings()
			settings.LockAfter = lockChoice
			root.app.UpdateSettings(settings)
		}}
	}

	return &ui.Sheet{Title: "Lock when away", Subtitle: "Time in the background before Windgate locks", Items: items}
}

func tile(toolkit *kit.Kit, ic *icons.Icon) ui.Widget {
	return func(gtx Context) Dimensions {
		th := toolkit.Th
		return ui.Tile(gtx, ic, th.TextMuted, th.Window)
	}
}

type Appearance struct {
	app    ui.Host
	list   widget.List
	themes []widget.Clickable
	font   ui.Segmented
}

func NewAppearance(app ui.Host) *Appearance {
	appearance := &Appearance{app: app, themes: make([]widget.Clickable, len(theme.Names))}
	appearance.font.Value = max(slices.Index(fonts.TerminalFonts, app.Settings().TerminalFont), 0)
	return appearance
}

func (appearance *Appearance) Title() string { return "Appearance" }

func (appearance *Appearance) Layout(gtx Context) Dimensions {
	toolkit := appearance.app.Kit()
	settings := appearance.app.Settings()

	for index := range appearance.themes {
		if appearance.themes[index].Clicked(gtx) && settings.Theme != theme.Names[index] {
			settings.Theme = theme.Names[index]
			appearance.app.UpdateSettings(settings)
		}
	}

	if appearance.font.Changed(gtx) {
		settings.TerminalFont = fonts.TerminalFonts[appearance.font.Value]
		appearance.app.UpdateSettings(settings)
	}

	return ui.Page(gtx, &appearance.list,
		func(gtx Context) Dimensions { return appearance.grid(gtx, toolkit, settings.Theme) },
		func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return caption(gtx, toolkit, "Terminal font") }),
				layout.Rigid(func(gtx Context) Dimensions { return appearance.font.Layout(gtx, toolkit, fonts.TerminalFonts) }),
			)
		},
	)
}

func (appearance *Appearance) grid(gtx Context, toolkit *kit.Kit, current string) Dimensions {
	const cols = 3
	gap := gtx.Dp(10)
	width := (gtx.Constraints.Max.X - gap*(cols-1)) / cols
	var rows []layout.FlexChild

	rows = append(rows, layout.Rigid(func(gtx Context) Dimensions { return caption(gtx, toolkit, "Theme") }))

	for start := 0; start < len(theme.Names); start += cols {
		rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
			var cells []layout.FlexChild

			for index := start; index < min(start+cols, len(theme.Names)); index++ {
				if index > start {
					cells = append(cells, layout.Rigid(func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(gap, 0)} }))
				}

				cells = append(cells, layout.Rigid(func(gtx Context) Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(width, gtx.Dp(118)))
					return appearance.swatch(gtx, toolkit, index, theme.Names[index] == current)
				}))
			}

			return layout.Inset{Bottom: unit.Dp(gap)}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{}.Layout(gtx, cells...)
			})
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (appearance *Appearance) swatch(gtx Context, toolkit *kit.Kit, index int, on bool) Dimensions {
	th := toolkit.Th
	colors := theme.New(theme.Names[index])
	clk := &appearance.themes[index]

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		ui.Choice(gtx, "", on)
		size := gtx.Constraints.Max
		preview := image.Rect(0, 0, size.X, size.Y-gtx.Dp(30))
		radius := gtx.Dp(14)
		kit.RRect(gtx, preview, radius, colors.Window)

		line := func(y, width int, tint color.NRGBA) {
			x := gtx.Dp(14)
			area := image.Rect(x, y, x+width, y+gtx.Dp(6))
			kit.RRect(gtx, area, area.Dy()/2, tint)
		}

		inner := preview.Dx() - gtx.Dp(28)
		line(gtx.Dp(18), inner*2/3, colors.Accent)
		line(gtx.Dp(32), inner, colors.TextMuted)
		line(gtx.Dp(46), inner*3/4, colors.TextFaint)
		line(gtx.Dp(60), inner/2, colors.TextMuted)

		border := kit.Fade(th.Border, 0.9)
		width := float32(gtx.Dp(1))

		if on {
			border, width = th.Accent, float32(gtx.Dp(2))
		}

		kit.Border(gtx, preview, radius, width, border)

		gtx.Constraints = layout.Exact(image.Pt(size.X, gtx.Dp(26)))
		layoutOffset(gtx, preview.Max.Y+gtx.Dp(4), func(gtx Context) Dimensions {
			weight := font.Normal
			tint := th.TextMuted

			if on {
				weight, tint = font.SemiBold, th.Text
			}

			return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextCaption, Color: tint, Weight: weight, MaxLines: 1, Align: text.Middle}, theme.Labels[index])
		})
		return Dimensions{Size: size}
	})
}

type Terminal struct {
	app    ui.Host
	list   widget.List
	bigger widget.Clickable
	small  widget.Clickable
	cursor ui.Segmented
	blink  widget.Bool
}

var cursorNames = []string{config.CursorBlock, config.CursorBar, config.CursorUnderline}

func NewTerminal(app ui.Host) *Terminal {
	terminal := &Terminal{app: app}
	terminal.cursor.Value = max(slices.Index(cursorNames, app.Settings().CursorStyle), 0)
	return terminal
}

func (terminal *Terminal) Title() string { return "Terminal" }

func (terminal *Terminal) Layout(gtx Context) Dimensions {
	toolkit := terminal.app.Kit()
	th := toolkit.Th
	settings := terminal.app.Settings()
	terminal.blink.Value = settings.CursorBlink

	changed := false

	if terminal.bigger.Clicked(gtx) && settings.FontSize < maxFont {
		settings.FontSize++
		changed = true
	}

	if terminal.small.Clicked(gtx) && settings.FontSize > minFont {
		settings.FontSize--
		changed = true
	}

	if terminal.cursor.Changed(gtx) {
		settings.CursorStyle = cursorNames[terminal.cursor.Value]
		changed = true
	}

	if terminal.blink.Update(gtx) {
		settings.CursorBlink = terminal.blink.Value
		changed = true
	}

	if changed {
		terminal.app.UpdateSettings(settings)
	}

	return ui.Page(gtx, &terminal.list,
		func(gtx Context) Dimensions { return termPreview(gtx, toolkit, settings) },
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "Text",
				func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, nil, ui.RowOpts{
						Title: "Text size",
						Trailing: func(gtx Context) Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx Context) Dimensions {
									return ui.IconButton(gtx, toolkit, &terminal.small, icons.Minus, "Smaller text", th.Text)
								}),
								layout.Rigid(func(gtx Context) Dimensions {
									gtx.Constraints.Min.X = gtx.Dp(36)
									return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
										return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextBody, Weight: font.SemiBold}, strconv.Itoa(int(settings.FontSize)))
									})
								}),
								layout.Rigid(func(gtx Context) Dimensions {
									return ui.IconButton(gtx, toolkit, &terminal.bigger, icons.Add, "Larger text", th.Text)
								}),
							)
						},
					})
				},
				func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, nil, ui.RowOpts{Title: "Blinking cursor", Trailing: func(gtx Context) Dimensions { return toolkit.Toggle(gtx, &terminal.blink) }})
				},
			)
		},
		func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return caption(gtx, toolkit, "Cursor") }),
				layout.Rigid(func(gtx Context) Dimensions {
					return terminal.cursor.Layout(gtx, toolkit, []string{"Block", "Bar", "Underline"})
				}),
			)
		},
	)
}

type Security struct {
	app     ui.Host
	list    widget.List
	current widget.Editor
	next    widget.Editor
	confirm widget.Editor
	save    widget.Clickable
	remove  widget.Clickable
	err     string
	bad     *widget.Editor
}

func NewSecurity(app ui.Host) *Security {
	security := &Security{app: app}
	ui.SetupField(&security.current, key.HintPassword, true)
	ui.SetupField(&security.next, key.HintPassword, true)
	ui.SetupField(&security.confirm, key.HintPassword, true)
	return security
}

func (security *Security) Title() string { return "Master password" }

func (security *Security) Layout(gtx Context) Dimensions {
	toolkit := security.app.Kit()
	has := security.app.Vault().HasPassword()

	if security.save.Clicked(gtx) {
		security.apply(has, false)
	}

	if security.remove.Clicked(gtx) {
		security.apply(has, true)
	}

	children := []ui.Widget{
		func(gtx Context) Dimensions {
			msg := "Set a master password to encrypt your hosts and keys with it. Windgate asks for it every time it opens."

			if has {
				msg = "Your vault is locked with a master password. Windgate asks for it every time it opens."
			}

			return ui.Caption(gtx, toolkit, msg)
		},
	}

	rows := []ui.Widget{}

	if has {
		rows = append(rows, func(gtx Context) Dimensions {
			return ui.FormRow(gtx, toolkit, "Current", &security.current, ui.FormOpts{Hint: "Password", Invalid: security.bad == &security.current})
		})
	}

	rows = append(rows,
		func(gtx Context) Dimensions {
			return ui.FormRow(gtx, toolkit, "New", &security.next, ui.FormOpts{Hint: "At least 10 characters", Invalid: security.bad == &security.next})
		},
		func(gtx Context) Dimensions {
			return ui.FormRow(gtx, toolkit, "Repeat", &security.confirm, ui.FormOpts{Hint: "Same again", Invalid: security.bad == &security.confirm})
		},
	)

	children = append(children, func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return ui.Section(gtx, toolkit, "", rows...) }),
			layout.Rigid(func(gtx Context) Dimensions {
				if security.err == "" {
					return Dimensions{}
				}

				return layout.Inset{Left: 4, Top: 8}.Layout(gtx, func(gtx Context) Dimensions {
					return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextCaption, Color: toolkit.Th.Danger, MaxLines: 3}, security.err)
				})
			}),
		)
	})

	label := "Set password"

	if has {
		label = "Change password"
	}

	actions := []ui.Widget{func(gtx Context) Dimensions {
		return ui.ActionRow(gtx, toolkit, &security.save, icons.Lock, label, ui.Primary)
	}}

	if has {
		actions = append(actions, func(gtx Context) Dimensions {
			return ui.ActionRow(gtx, toolkit, &security.remove, icons.Delete, "Remove password", ui.Destructive)
		})
	}

	children = append(children, func(gtx Context) Dimensions { return ui.Section(gtx, toolkit, "", actions...) })

	return ui.Page(gtx, &security.list, children...)
}

func (security *Security) apply(has, remove bool) {
	next := security.next.Text()

	if !remove {
		if err := vault.CheckPassword(next, security.confirm.Text()); err != nil {
			security.bad, security.err = ui.PasswordField(err, &security.next, &security.confirm), ui.Sentence(err)
			return
		}
	} else {
		next = ""
	}

	if err := security.app.Vault().SetPassword(security.current.Text(), next); err != nil {
		security.bad, security.err = &security.current, "The current password isn't right."
		return
	}

	if !remove {
		if err := security.app.Vault().SetOSUnlock(false); err != nil {
			security.app.Notify("Couldn't require the password", ui.Sentence(err))
			return
		}
	}

	security.bad, security.err = nil, ""

	switch {
	case remove:
		security.app.Notify("Password removed", "Windgate opens without asking for it.")
	case has:
		security.app.Notify("Password changed", "Use the new one next time.")
	default:
		security.app.Notify("Password set", "Windgate will ask for it when it opens.")
	}

	security.app.Pop()
}

type About struct {
	app  ui.Host
	list widget.List
}

func NewAbout(app ui.Host) *About { return &About{app: app} }

func (about *About) Title() string { return "About" }

func (about *About) Layout(gtx Context) Dimensions {
	toolkit := about.app.Kit()

	return ui.Page(gtx, &about.list,
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, nil, ui.RowOpts{Title: "Version", Value: version.Version})
				},
				func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, nil, ui.RowOpts{Title: "License", Value: "MIT"})
				},
				func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, nil, ui.RowOpts{Title: "Made by", Value: "AlesixDev"})
				},
			)
		},
		func(gtx Context) Dimensions {
			return ui.Caption(gtx, toolkit, "Windgate is open source. The embedded fonts are under the SIL Open Font License and the icons come from MingCute.")
		},
	)
}

func caption(gtx Context, toolkit *kit.Kit, value string) Dimensions {
	return ui.Heading(gtx, toolkit, value)
}

func layoutOffset(gtx Context, y int, content ui.Widget) {
	defer opOffset(gtx, y).Pop()
	content(gtx)
}

func opOffset(gtx Context, y int) op.TransformStack {
	return op.Offset(image.Pt(0, y)).Push(gtx.Ops)
}
