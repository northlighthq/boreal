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

func (d *Intro) welcome(gtx C) D {
	k := d.h.Kit()
	th := k.Th

	point := func(ic *icons.Icon, title, text string) layout.Widget {
		return func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return ic.Layout(gtx, 18, th.TextMuted) }),
				layout.Rigid(kit.Gap(14)),
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Weight: font.Medium}, title) }),
						layout.Rigid(kit.Gap(2)),
						layout.Rigid(func(gtx C) D {
							return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, text)
						}),
					)
				}),
			)
		}
	}

	return d.card(gtx,
		point(icons.Server, "Hosts", "Keep your servers in folders and connect with a double click."),
		point(icons.Terminal, "Terminal", "A fast terminal of its own, with tabs and split panes."),
		point(icons.Key, "Tools", "Keys, port forwarding, SFTP and snippets in one window."),
		point(icons.Lock, "Private", "Everything stays encrypted on this "+vault.Device+"."),
	)
}

func (d *Intro) look(gtx C) D {
	current := d.h.Settings().Theme
	const perRow = 5
	var rows []layout.FlexChild

	for start := 0; start < len(theme.Names); start += perRow {
		cards := make([]layout.FlexChild, 0, 2*perRow)

		for i := start; i < start+perRow; i++ {
			if i > start {
				cards = append(cards, layout.Rigid(kit.Gap(12)))
			}

			if i >= len(theme.Names) {
				cards = append(cards, layout.Flexed(1, func(gtx C) D { return D{} }))
				continue
			}

			name := theme.Names[i]
			cards = append(cards, layout.Flexed(1, func(gtx C) D {
				return d.themeCard(gtx, &d.themes[i], name, theme.Labels[i], name == current)
			}))
		}

		if start > 0 {
			rows = append(rows, layout.Rigid(kit.Gap(14)))
		}

		rows = append(rows, layout.Rigid(func(gtx C) D { return layout.Flex{}.Layout(gtx, cards...) }))
	}

	rows = append(rows,
		layout.Rigid(kit.Gap(22)),
		layout.Rigid(func(gtx C) D {
			return d.card(gtx, d.row("App icon", "How Windgate looks in the taskbar and Alt+Tab.", func(gtx C) D {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return d.iconChoice(gtx, &d.iconDark, false) }),
					layout.Rigid(kit.Gap(10)),
					layout.Rigid(func(gtx C) D { return d.iconChoice(gtx, &d.iconLight, true) }),
				)
			}))
		}),
	)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (d *Intro) iconChoice(gtx C, clk *widget.Clickable, light bool) D {
	th := d.h.Kit().Th
	selected := (d.h.Settings().AppIcon == config.AppIconLight) == light

	return clk.Layout(gtx, func(gtx C) D {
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
		return D{Size: outer.Max}
	})
}

func (d *Intro) themeCard(gtx C, clk *widget.Clickable, name, label string, selected bool) D {
	k := d.h.Kit()
	th := k.Th
	t := theme.New(name)

	return clk.Layout(gtx, func(gtx C) D {
		w := gtx.Constraints.Max.X
		h := gtx.Dp(thumbHeight)
		r := image.Rect(0, 0, w, h)
		radius := gtx.Dp(th.Radius)
		thumb := clip.UniformRRect(r, radius).Push(gtx.Ops)
		paint.Fill(gtx.Ops, t.Frame)

		rail := gtx.Dp(14)
		sheet := image.Rect(rail, gtx.Dp(10), w, h)
		inner := gtx.Dp(th.RadiusSmall)
		paint.FillShape(gtx.Ops, t.Editor, clip.RRect{Rect: sheet, NW: inner}.Op(gtx.Ops))

		for i := range 3 {
			y := gtx.Dp(14) + i*gtx.Dp(9)
			kit.RRect(gtx, image.Rect(gtx.Dp(5), y, gtx.Dp(10), y+gtx.Dp(3)), gtx.Dp(1), kit.Fade(t.TextMuted, 0.7))
		}

		for i, frac := range []float32{0.7, 0.45, 0.55} {
			y := sheet.Min.Y + gtx.Dp(9) + i*gtx.Dp(9)
			x0 := sheet.Min.X + gtx.Dp(8)
			x1 := x0 + int(float32(sheet.Dx()-gtx.Dp(16))*frac)
			kit.RRect(gtx, image.Rect(x0, y, x1, y+gtx.Dp(3)), gtx.Dp(1), kit.Fade(previewLine(t, i), 0.75))
		}

		dot := gtx.Dp(8)
		kit.RRect(gtx, image.Rect(w-dot-gtx.Dp(8), h-dot-gtx.Dp(8), w-gtx.Dp(8), h-gtx.Dp(8)), dot/2, t.Accent)
		thumb.Pop()

		line, width := t.Border, float32(1)

		switch {
		case selected:
			line, width = th.Accent, 2
		case clk.Hovered():
			line = th.TextMuted
		}

		kit.Border(gtx, r, radius, width, line)

		labelDims := layout.Inset{Top: unit.Dp(float32(h)/gtx.Metric.PxPerDp + 8)}.Layout(gtx, func(gtx C) D {
			style := kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}

			if selected {
				style.Color, style.Weight = th.Text, font.Medium
			}

			return k.Label(gtx, style, label)
		})

		return D{Size: image.Pt(w, labelDims.Size.Y)}
	})
}

func (d *Intro) terminal(gtx C) D {
	k := d.h.Kit()
	names := make([]string, len(d.h.Profiles()))

	for i, p := range d.h.Profiles() {
		names[i] = p.Name
	}

	return d.card(gtx,
		d.row("Default shell", "Opens in every new local tab.", func(gtx C) D {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(controlWidth))
			return k.Select(gtx, &d.shell, names)
		}),
		d.row("Font", "Used by every terminal.", func(gtx C) D {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(controlWidth))
			return k.Select(gtx, &d.termFont, fonts.TerminalFonts)
		}),
		d.row("Cursor", "", func(gtx C) D {
			return k.Segmented(gtx, &d.cursor, []string{"Block", "Bar", "Underline"})
		}),
	)
}

func (d *Intro) security(gtx C) D {
	k := d.h.Kit()
	th := k.Th

	note := func(text string) layout.Widget {
		return func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, text)
		}
	}

	if d.h.Vault().HasPassword() {
		return d.card(gtx, note("Your vault already has a master password. You can change it in Settings → Security."))
	}

	keyless := !d.h.Vault().OSUnlock()
	title, hint := "Master password", fmt.Sprintf("At least %d characters, or leave empty", minPassword)
	text := "Optional. Asked when Windgate opens or locks."

	if keyless {
		hint, text = fmt.Sprintf("At least %d characters", minPassword), "Required here, there's no system keyring on this "+vault.Device+"."
	}

	field := func(ed *widget.Editor, hint string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx C) D {
				return k.Field(gtx, ed, kit.FieldOpts{Icon: icons.Lock, Hint: hint, Invalid: d.passErr != ""})
			})
		})
	}

	password := func(gtx C) D {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Weight: font.Medium}, title) }),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 2, Bottom: 4}.Layout(gtx, note(text))
			}),
			field(&d.password, hint),
			field(&d.confirm, "Repeat it"),
		}

		if d.passErr != "" {
			children = append(children, layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 8}.Layout(gtx, func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Danger, MaxLines: 3}, d.passErr)
				})
			}))
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}

	if keyless {
		return d.card(gtx, password, note("Windgate asks for this password every time it opens. If you forget it, Windgate can't open the vault again."))
	}

	unlock := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return k.Checkbox(gtx, &d.osUnlock, "Also open the vault with my "+vault.OSOwner+", without typing it")
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 6}.Layout(gtx, note("If you forget the master password and turn the "+vault.OSName+" option off, Windgate can't open the vault again."))
			}),
		)
	}

	return d.card(gtx, password, unlock)
}

func (d *Intro) servers(gtx C) D {
	k := d.h.Kit()
	th := k.Th

	option := func(clk *widget.Clickable, ic *icons.Icon, title, text, button string, done bool) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx C) D {
				m := op.Record(gtx.Ops)
				dims := layout.UniformInset(14).Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return ic.Layout(gtx, 20, th.TextMuted) }),
						layout.Rigid(kit.Gap(14)),
						layout.Flexed(1, func(gtx C) D {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Weight: font.Medium}, title) }),
								layout.Rigid(kit.Gap(2)),
								layout.Rigid(func(gtx C) D {
									return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, text)
								}),
							)
						}),
						layout.Rigid(kit.Gap(12)),
						layout.Rigid(func(gtx C) D {
							if done {
								return icons.Check.Layout(gtx, 18, th.Text)
							}

							return k.Button(gtx, clk, kit.Secondary, nil, button)
						}),
					)
				})
				call := m.Stop()
				r := image.Rectangle{Max: dims.Size}
				kit.RRect(gtx, r, gtx.Dp(th.Radius), kit.Lerp(th.Editor, th.Text, cardLift))
				kit.Border(gtx, r, gtx.Dp(th.Radius), 1, th.Border)
				call.Add(gtx.Ops)
				return dims
			})
		})
	}

	var children []layout.FlexChild

	if d.sshHosts > 0 {
		children = append(children, option(&d.importSSH, icons.DownloadOutline, "Import ~/.ssh/config",
			fmt.Sprintf("I found %d hosts there. Their keys come along too.", d.sshHosts), "Import", d.imported))
	}

	children = append(children,
		option(&d.addHost, icons.PlusOutline, "Add a host", "Type the address, user and how to log in.", "Add", d.openEditor),
		layout.Rigid(func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, keys.Label("You can also skip this: local terminals work right away, and Ctrl+Shift+P connects to any user@host."))
		}),
	)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (d *Intro) done(gtx C) D {
	k := d.h.Kit()
	th := k.Th
	rows := make([]layout.Widget, 0, len(shortcuts))

	for _, sc := range shortcuts {
		rows = append(rows, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D { return k.Label(gtx, kit.TextStyle{}, sc[0]) }),
				layout.Rigid(func(gtx C) D { return k.Badge(gtx, keys.Label(sc[1]), th.TextMuted) }),
			)
		})
	}

	return d.card(gtx, rows...)
}

func (d *Intro) card(gtx C, rows ...layout.Widget) D {
	th := d.h.Kit().Th
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	macro := op.Record(gtx.Ops)
	items := make([]layout.FlexChild, 0, 2*len(rows))

	for i, row := range rows {
		if i > 0 {
			items = append(items, layout.Rigid(func(gtx C) D {
				kit.Rect(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(1)), th.Divider)
				return D{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))}
			}))
		}

		items = append(items, layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: cardPadX, Right: cardPadX, Top: cardPadY, Bottom: cardPadY}.Layout(gtx, func(gtx C) D {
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

func (d *Intro) row(title, text string, control layout.Widget) layout.Widget {
	k := d.h.Kit()
	th := k.Th

	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Weight: font.Medium}, title) }),
					layout.Rigid(func(gtx C) D {
						if text == "" {
							return D{}
						}

						return layout.Inset{Top: 2}.Layout(gtx, func(gtx C) D {
							return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, text)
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

func previewLine(t *theme.Theme, i int) color.NRGBA {
	switch {
	case !t.Colorful():
		return t.Text
	case i == 0:
		return t.Accent
	case i == 2:
		return t.Success
	}

	return t.Text
}
