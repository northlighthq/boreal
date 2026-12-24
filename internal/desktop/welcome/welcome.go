package welcome

import (
	"image"
	"sort"
	"strconv"
	"time"

	"gioui.org/layout"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/mark"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/hosts"
)

type Screen struct {
	shownAt time.Time
	app     base.Host
	Hidden  bool

	newTerm  kit.Row
	newHost  kit.Row
	import_  kit.Row
	commands kit.Row
	recent   map[string]*kit.Row

	hosts    []vault.Host
	hostsRev uint64
	hostsOK  bool
}

func (screen *Screen) recentHosts(store *vault.Vault) []vault.Host {
	if rev := store.Revision(); !screen.hostsOK || rev != screen.hostsRev {
		screen.hosts, screen.hostsRev, screen.hostsOK = RecentHosts(store, 3), rev, true
	}

	return screen.hosts
}

func RecentHosts(store *vault.Vault, count int) []vault.Host {
	hosts := store.Snapshot().Hosts
	sort.Slice(hosts, func(index, next int) bool { return hosts[index].LastUsed.After(hosts[next].LastUsed) })

	var out []vault.Host

	for _, host := range hosts {
		if host.LastUsed.IsZero() && len(out) >= 2 {
			continue
		}

		out = append(out, host)

		if len(out) == count {
			break
		}
	}

	return out
}

func (screen *Screen) Layout(gtx Context) Dimensions {
	app := screen.app

	if ev := screen.newTerm.Update(gtx); ev.Click {
		app.NewLocalTab(app.DefaultProfile())
	}

	if ev := screen.newHost.Update(gtx); ev.Click {
		app.OpenDocked(base.Right, hosts.NewEditor(app, hosts.Defaults()))
	}

	if ev := screen.import_.Update(gtx); ev.Click {
		app.ImportSSHConfig()
	}

	if ev := screen.commands.Update(gtx); ev.Click {
		app.ShowPalette()
	}

	ui := app.Kit()
	th := ui.Th
	recent := screen.recentHosts(app.Vault())

	if th.Launcher {
		return screen.launcher(app, gtx, recent)
	}

	return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(48), gtx.Dp(360))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X

		children := []layout.FlexChild{
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
					return mark.Paint(gtx, th.Name, th.LogoSize, kit.Fade(th.TextFaint, 0.55))
				})
			}),
			layout.Rigid(kit.Gap(th.LogoGap)),
			layout.Rigid(func(gtx Context) Dimensions {
				return screen.action(app, gtx, &screen.newTerm, icons.Terminal, "New terminal", "")
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				return screen.action(app, gtx, &screen.newHost, icons.PlusOutline, "New host", "")
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				return screen.action(app, gtx, &screen.import_, icons.Download, "Import from ~/.ssh/config", "")
			}),
		}

		if len(recent) > 0 {
			children = append(children, layout.Rigid(kit.Gap(18)))

			for _, host := range recent {
				children = append(children, layout.Rigid(func(gtx Context) Dimensions { return screen.recentRow(app, gtx, host) }))
			}
		}

		children = append(children,
			layout.Rigid(kit.Gap(18)),
			layout.Rigid(func(gtx Context) Dimensions {
				return screen.action(app, gtx, &screen.commands, nil, "Show all commands", "Ctrl+Shift+P")
			}),
		)

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (screen *Screen) action(app base.Host, gtx Context, row *kit.Row, ic *icons.Icon, label, hint string) Dimensions {
	ui := app.Kit()
	th := ui.Th
	hv := ui.Hover(gtx, kit.Key(row, 9), row.Hovered())
	fg := kit.Lerp(th.TextMuted, th.Text, hv)

	return layout.Inset{Left: -12, Right: -12}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Row(gtx, row, kit.RowOpts{Height: 30}, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					if ic == nil {
						return Dimensions{}
					}

					return layout.Inset{Right: 10}.Layout(gtx, func(gtx Context) Dimensions { return ic.Layout(gtx, 16, kit.Lerp(th.TextFaint, th.Text, hv)) })
				}),
				layout.Flexed(1, func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Color: fg, MaxLines: 1}, label) }),
				layout.Rigid(func(gtx Context) Dimensions {
					if hint == "" {
						return Dimensions{}
					}

					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, hint)
				}),
			)
		})
	})
}

func (screen *Screen) recentRow(app base.Host, gtx Context, host vault.Host) Dimensions {
	ui := app.Kit()
	th := app.Kit().Th

	if screen.recent == nil {
		screen.recent = map[string]*kit.Row{}
	}

	row := screen.recent[host.ID]

	if row == nil {
		row = &kit.Row{}
		screen.recent[host.ID] = row
	}

	if ev := row.Update(gtx); ev.Click {
		app.Connect(host)
	}

	ic, tint := base.HostIcon(app.Settings(), host.OS)

	return layout.Inset{Left: -12, Right: -12}.Layout(gtx, func(gtx Context) Dimensions {
		hv := ui.Hover(gtx, kit.Key(row, 9), row.Hovered())
		fg := kit.Lerp(th.TextMuted, th.Text, hv)
		return ui.Row(gtx, row, kit.RowOpts{Height: 30}, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return ic.Layout(gtx, 16, ui.IconTint(tint, kit.Lerp(th.TextFaint, th.Text, hv)))
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Color: kit.Lerp(fg, th.Text, 0.6)}, host.Title())
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, MaxLines: 1}, host.Target())
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					if host.LastUsed.IsZero() {
						return Dimensions{}
					}

					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, ago(time.Since(host.LastUsed)))
				}),
			)
		})
	})
}

func ago(wait time.Duration) string {
	switch {
	case wait < time.Minute:
		return "just now"
	case wait < time.Hour:
		return strconv.Itoa(int(wait.Minutes())) + " min ago"
	case wait < 24*time.Hour:
		return strconv.Itoa(int(wait.Hours())) + " h ago"
	case wait < 48*time.Hour:
		return "yesterday"
	default:
		return strconv.Itoa(int(wait.Hours()/24)) + " days ago"
	}
}

func New(app base.Host) *Screen {
	return &Screen{app: app}
}

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)
