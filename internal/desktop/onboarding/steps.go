package onboarding

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/fonts"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/mark"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/vault"
)

func (intro *Intro) welcome(gtx Context) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th

	point := func(ic *icons.Icon, title, text string) layout.Widget {
		return func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return ic.Layout(gtx, 18, th.TextMuted) }),
				layout.Rigid(kit.Gap(14)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Weight: font.Medium}, title) }),
						layout.Rigid(kit.Gap(2)),
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, text)
						}),
					)
				}),
			)
		}
	}

	return intro.card(gtx,
		point(icons.Server, "Hosts", "Keep your servers in folders and connect with a double click."),
		point(icons.Terminal, "Terminal", "A fast terminal of its own, with tabs and split panes."),
		point(icons.Key, "Tools", "Keys, port forwarding, SFTP and snippets in one window."),
		point(icons.Lock, "Private", "Everything stays encrypted on this "+vault.Device+"."),
	)
}

func (intro *Intro) look(gtx Context) Dimensions {
	current := intro.app.Settings().Theme
	const perRow = 5
	var rows []layout.FlexChild

	for start := 0; start < len(theme.Names); start += perRow {
		cards := make([]layout.FlexChild, 0, 2*perRow)

		for index := start; index < start+perRow; index++ {
			if index > start {
				cards = append(cards, layout.Rigid(kit.Gap(12)))
			}

			if index >= len(theme.Names) {
				cards = append(cards, layout.Flexed(1, func(gtx Context) Dimensions { return Dimensions{} }))
				continue
			}

			name := theme.Names[index]
			cards = append(cards, layout.Flexed(1, func(gtx Context) Dimensions {
				return intro.themeCard(gtx, &intro.themes[index], name, theme.Labels[index], name == current)
			}))
		}

		if start > 0 {
			rows = append(rows, layout.Rigid(kit.Gap(14)))
		}

		rows = append(rows, layout.Rigid(func(gtx Context) Dimensions { return layout.Flex{}.Layout(gtx, cards...) }))
	}

	rows = append(rows,
		layout.Rigid(kit.Gap(22)),
		layout.Rigid(func(gtx Context) Dimensions {
			return intro.card(gtx, intro.row("App icon", "How Windgate looks in the taskbar and Alt+Tab.", func(gtx Context) Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions { return intro.iconChoice(gtx, &intro.iconDark, false) }),
					layout.Rigid(kit.Gap(10)),
					layout.Rigid(func(gtx Context) Dimensions { return intro.iconChoice(gtx, &intro.iconLight, true) }),
				)
			}))
		}),
	)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (intro *Intro) iconChoice(gtx Context, clk *widget.Clickable, light bool) Dimensions {
	th := intro.app.Kit().Th
	selected := (intro.app.Settings().AppIcon == config.AppIconLight) == light

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		side := gtx.Dp(iconTile)
		ring := gtx.Dp(iconRing)
		radius := int(float32(side) * iconTileCorner)
		outer := image.Rect(0, 0, side+2*ring, side+2*ring)
		line, width := th.Border, float32(1)

		switch {
		case selected:
			line, width = th.Accent, 2
		case clk.Hovered():
			line = th.TextMuted
		}

		kit.Border(gtx, outer, radius+ring, width, line)

		tile := op.Offset(image.Pt(ring, ring)).Push(gtx.Ops)
		plate, glyph := mark.IconColors(light)
		kit.RRect(gtx, image.Rect(0, 0, side, side), radius, plate)
		markSize := mark.Size(gtx, "", unit.Dp(float32(side)*iconTileMark/gtx.Metric.PxPerDp))
		offset := op.Offset(image.Pt((side-markSize.X)/2, (side-markSize.Y)/2)).Push(gtx.Ops)
		mark.Paint(gtx, "", unit.Dp(float32(markSize.Y)/gtx.Metric.PxPerDp), glyph)
		offset.Pop()
		tile.Pop()
		return Dimensions{Size: outer.Max}
	})
}

func (intro *Intro) themeCard(gtx Context, clk *widget.Clickable, name, label string, selected bool) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th
	colors := theme.New(name)

	return clk.Layout(gtx, func(gtx Context) Dimensions {
		span := gtx.Constraints.Max.X
		height := gtx.Dp(thumbHeight)
		area := image.Rect(0, 0, span, height)
		radius := gtx.Dp(th.Radius)
		thumb := clip.UniformRRect(area, radius).Push(gtx.Ops)
		paint.Fill(gtx.Ops, colors.Frame)

		rail := gtx.Dp(14)
		sheet := image.Rect(rail, gtx.Dp(10), span, height)
		inner := gtx.Dp(th.RadiusSmall)
		paint.FillShape(gtx.Ops, colors.Editor, clip.RRect{Rect: sheet, NW: inner}.Op(gtx.Ops))

		for index := range 3 {
			y := gtx.Dp(14) + index*gtx.Dp(9)
			kit.RRect(gtx, image.Rect(gtx.Dp(5), y, gtx.Dp(10), y+gtx.Dp(3)), gtx.Dp(1), kit.Fade(colors.TextMuted, 0.7))
		}

		for index, frac := range []float32{0.7, 0.45, 0.55} {
			y := sheet.Min.Y + gtx.Dp(9) + index*gtx.Dp(9)
			x0 := sheet.Min.X + gtx.Dp(8)
			x1 := x0 + int(float32(sheet.Dx()-gtx.Dp(16))*frac)
			kit.RRect(gtx, image.Rect(x0, y, x1, y+gtx.Dp(3)), gtx.Dp(1), kit.Fade(previewLine(colors, index), 0.75))
		}

		dot := gtx.Dp(8)
		kit.RRect(gtx, image.Rect(span-dot-gtx.Dp(8), height-dot-gtx.Dp(8), span-gtx.Dp(8), height-gtx.Dp(8)), dot/2, colors.Accent)
		thumb.Pop()

		line, width := colors.Border, float32(1)

		switch {
		case selected:
			line, width = th.Accent, 2
		case clk.Hovered():
			line = th.TextMuted
		}

		kit.Border(gtx, area, radius, width, line)

		labelDims := layout.Inset{Top: unit.Dp(float32(height)/gtx.Metric.PxPerDp + 8)}.Layout(gtx, func(gtx Context) Dimensions {
			style := kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}

			if selected {
				style.Color, style.Weight = th.Text, font.Medium
			}

			return ui.Label(gtx, style, label)
		})

		return Dimensions{Size: image.Pt(span, labelDims.Size.Y)}
	})
}

func (intro *Intro) terminal(gtx Context) Dimensions {
	ui := intro.app.Kit()
	names := make([]string, len(intro.app.Profiles()))

	for index, profile := range intro.app.Profiles() {
		names[index] = profile.Name
	}

	return intro.card(gtx,
		intro.row("Default shell", "Opens in every new local tab.", func(gtx Context) Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(controlWidth))
			return ui.Select(gtx, &intro.shell, names)
		}),
		intro.row("Font", "Used by every terminal.", func(gtx Context) Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(controlWidth))
			return ui.Select(gtx, &intro.termFont, fonts.TerminalFonts)
		}),
		intro.row("Cursor", "", func(gtx Context) Dimensions {
			return ui.Segmented(gtx, &intro.cursor, []string{"Block", "Bar", "Underline"})
		}),
	)
}

func (intro *Intro) security(gtx Context) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th

	note := func(text string) layout.Widget {
		return func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, text)
		}
	}

	if intro.app.Vault().HasPassword() {
		return intro.card(gtx, note("Your vault already has a master password. You can change it in Settings → Security."))
	}

	keyless := !intro.app.Vault().OSUnlock()
	title, hint := "Master password", fmt.Sprintf("At least %d characters, or leave empty", minPassword)
	text := "Optional. Asked when Windgate opens or locks."

	if keyless {
		hint, text = fmt.Sprintf("At least %d characters", minPassword), "Required here, there's no system keyring on this "+vault.Device+"."
	}

	field := func(ed *widget.Editor, hint string) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Field(gtx, ed, kit.FieldOpts{Icon: icons.Lock, Hint: hint, Invalid: intro.passErr != ""})
			})
		})
	}

	password := func(gtx Context) Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Weight: font.Medium}, title) }),
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Top: 2, Bottom: 4}.Layout(gtx, note(text))
			}),
			field(&intro.password, hint),
			field(&intro.confirm, "Repeat it"),
		}

		if intro.passErr != "" {
			children = append(children, layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Top: 8}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Danger, MaxLines: 3}, intro.passErr)
				})
			}))
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}

	if keyless {
		return intro.card(gtx, password, note("Windgate asks for this password every time it opens. If you forget it, Windgate can't open the vault again."))
	}

	unlock := func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Checkbox(gtx, &intro.osUnlock, "Also open the vault with my "+vault.OSOwner+", without typing it")
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Top: 6}.Layout(gtx, note("If you forget the master password and turn the "+vault.OSName+" option off, Windgate can't open the vault again."))
			}),
		)
	}

	return intro.card(gtx, password, unlock)
}

func (intro *Intro) servers(gtx Context) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th

	option := func(clk *widget.Clickable, ic *icons.Icon, title, text, button string, done bool) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx Context) Dimensions {
				macro := op.Record(gtx.Ops)
				dims := layout.UniformInset(14).Layout(gtx, func(gtx Context) Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions { return ic.Layout(gtx, 20, th.TextMuted) }),
						layout.Rigid(kit.Gap(14)),
						layout.Flexed(1, func(gtx Context) Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Weight: font.Medium}, title) }),
								layout.Rigid(kit.Gap(2)),
								layout.Rigid(func(gtx Context) Dimensions {
									return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, text)
								}),
							)
						}),
						layout.Rigid(kit.Gap(12)),
						layout.Rigid(func(gtx Context) Dimensions {
							if done {
								return icons.Check.Layout(gtx, 18, th.Text)
							}

							return ui.Button(gtx, clk, kit.Secondary, nil, button)
						}),
					)
				})
				call := macro.Stop()
				area := image.Rectangle{Max: dims.Size}
				kit.RRect(gtx, area, gtx.Dp(th.Radius), kit.Lerp(th.Editor, th.Text, cardLift))
				kit.Border(gtx, area, gtx.Dp(th.Radius), 1, th.Border)
				call.Add(gtx.Ops)
				return dims
			})
		})
	}

	var children []layout.FlexChild

	if intro.sshHosts > 0 {
		children = append(children, option(&intro.importSSH, icons.DownloadOutline, "Import ~/.ssh/config",
			fmt.Sprintf("I found %d hosts there. Their keys come along too.", intro.sshHosts), "Import", intro.imported))
	}

	children = append(children,
		option(&intro.addHost, icons.PlusOutline, "Add a host", "Type the address, user and how to log in.", "Add", intro.openEditor),
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, keys.Label("You can also skip this: local terminals work right away, and Ctrl+Shift+P connects to any user@host."))
		}),
	)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (intro *Intro) done(gtx Context) Dimensions {
	ui := intro.app.Kit()
	th := ui.Th
	rows := make([]layout.Widget, 0, len(shortcuts))

	for _, sc := range shortcuts {
		rows = append(rows, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{}, sc[0]) }),
				layout.Rigid(func(gtx Context) Dimensions { return ui.Badge(gtx, keys.Label(sc[1]), th.TextMuted) }),
			)
		})
	}

	return intro.card(gtx, rows...)
}

func (intro *Intro) card(gtx Context, rows ...layout.Widget) Dimensions {
	th := intro.app.Kit().Th
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	macro := op.Record(gtx.Ops)
	items := make([]layout.FlexChild, 0, 2*len(rows))

	for index, row := range rows {
		if index > 0 {
			items = append(items, layout.Rigid(func(gtx Context) Dimensions {
				kit.Rect(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(1)), th.Divider)
				return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))}
			}))
		}

		items = append(items, layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: cardPadX, Right: cardPadX, Top: cardPadY, Bottom: cardPadY}.Layout(gtx, func(gtx Context) Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return row(gtx)
			})
		}))
	}

	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
	call := macro.Stop()
	box := image.Rectangle{Max: dims.Size}
	radius := gtx.Dp(th.Radius)
	kit.RRect(gtx, box, radius, kit.Lerp(th.Editor, th.Text, cardLift))
	kit.Border(gtx, box, radius, 1, th.Border)
	call.Add(gtx.Ops)
	return dims
}

func (intro *Intro) row(title, text string, control layout.Widget) layout.Widget {
	ui := intro.app.Kit()
	th := ui.Th

	return func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Weight: font.Medium}, title) }),
					layout.Rigid(func(gtx Context) Dimensions {
						if text == "" {
							return Dimensions{}
						}

						return layout.Inset{Top: 2}.Layout(gtx, func(gtx Context) Dimensions {
							return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, text)
						})
					}),
				)
			}),
			layout.Rigid(kit.Gap(16)),
			layout.Rigid(control),
		)
	}
}

const (
	thumbHeight    = 64
	iconTile       = 44
	iconTileCorner = 0.22
	iconTileMark   = 0.28
	iconRing       = 4
	controlWidth   = 220
	cardPadX       = 16
	cardPadY       = 14
	cardLift       = 0.04
)

func previewLine(colors *theme.Theme, index int) color.NRGBA {
	switch {
	case !colors.Colorful():
		return colors.Text
	case index == 0:
		return colors.Accent
	case index == 2:
		return colors.Success
	}

	return colors.Text
}
