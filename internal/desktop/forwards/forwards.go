package forwards

import (
	"fmt"
	"image"
	"sort"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/tunnel"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

const (
	fwdMenuToggle = iota
	fwdMenuEdit
	fwdMenuSep
	fwdMenuDelete
)

type Panel struct {
	enter kit.Entrance
	app   base.Host

	add      widget.Clickable
	emptyAdd widget.Clickable
	list     kit.ScrollList
	menu     kit.Menu
	rows     map[string]*fwdRow
	groups   map[string]*widget.Clickable
	rules    []vault.Forward
	items    []item
	hosts    map[string]vault.Host
	pick     vault.Forward
}

type item struct {
	profile string
	rule    *vault.Forward
}

type fwdRow struct {
	row    kit.Row
	toggle widget.Bool
}

func (panel *Panel) Title() string     { return "Port Forwarding" }
func (panel *Panel) Icon() *icons.Icon { return icons.ArrowsOutline }
func (panel *Panel) Side() base.Side   { return base.Right }
func (panel *Panel) Shortcut() string  { return "Alt+3" }

func (panel *Panel) Refresh() {
	app := panel.app
	data := app.Vault().Snapshot()
	panel.rules = data.Forwards
	panel.items = group(panel.rules)
	panel.hosts = map[string]vault.Host{}

	for _, host := range data.Hosts {
		panel.hosts[host.ID] = host
	}
}

func group(rules []vault.Forward) []item {
	var out []item
	byProfile := map[string][]int{}
	var names []string

	for index := range rules {
		name := rules[index].Profile

		if name == "" {
			out = append(out, item{rule: &rules[index]})
			continue
		}

		if _, ok := byProfile[name]; !ok {
			names = append(names, name)
		}

		byProfile[name] = append(byProfile[name], index)
	}

	sort.Slice(names, func(index, next int) bool { return strings.ToLower(names[index]) < strings.ToLower(names[next]) })

	for _, name := range names {
		out = append(out, item{profile: name})

		for _, index := range byProfile[name] {
			out = append(out, item{rule: &rules[index]})
		}
	}

	return out
}

func (panel *Panel) profileRules(name string) []vault.Forward {
	var out []vault.Forward

	for _, forward := range panel.rules {
		if forward.Profile == name {
			out = append(out, forward)
		}
	}

	return out
}

func (panel *Panel) Actions(gtx Context) Dimensions {
	app := panel.app

	if panel.add.Clicked(gtx) {
		app.OpenIn(panel, NewEditor(app, vault.Forward{Kind: vault.ForwardLocal}))
	}

	return app.Kit().IconButtonSized(gtx, &panel.add, icons.Add, false, 26, 18, app.Kit().Th.TextMuted)
}

func (panel *Panel) Body(gtx Context) Dimensions {
	defer panel.enter.Ready()

	app := panel.app
	ui := app.Kit()
	th := app.Kit().Th

	if panel.rows == nil {
		panel.rows = map[string]*fwdRow{}
	}

	panel.handleMenu(app)

	if len(panel.rules) == 0 {
		if panel.emptyAdd.Clicked(gtx) {
			app.OpenIn(panel, NewEditor(app, vault.Forward{Kind: vault.ForwardLocal}))
		}

		return app.Kit().EmptyState(gtx, icons.Forward, "No rules",
			"Create local or remote tunnels, or a SOCKS5 proxy, through your hosts.",
			func(gtx Context) Dimensions {
				return ui.Button(gtx, &panel.emptyAdd, kit.Secondary, icons.Add, "New rule")
			},
		)
	}

	shown := kit.Track(&panel.enter, panel.items, item.key)
	dims := ui.List(gtx, &panel.list, len(shown), func(gtx Context, index int) Dimensions {
		return panel.enter.Layout(gtx, shown[index].key(), func(gtx Context) Dimensions {
			if shown[index].rule == nil {
				return panel.profileHeader(gtx, shown[index].profile)
			}

			forward := *shown[index].rule
			fr := panel.rows[forward.ID]

			if fr == nil {
				fr = &fwdRow{}
				panel.rows[forward.ID] = fr
			}

			st, running := app.Tunnels().State(forward.ID)
			fr.toggle.Value = running && (st.Tunnel != nil || st.Starting)

			if fr.toggle.Update(gtx) {
				if fr.toggle.Value {
					app.Tunnels().Start(forward)
				} else {
					app.Tunnels().Stop(forward.ID)
				}
			}

			if ev := fr.row.Update(gtx); ev.Context {
				panel.pick = forward
				toggle := "Start"

				if running {
					toggle = "Stop"
				}

				panel.menu.Open([]kit.MenuItem{
					fwdMenuToggle: {Label: toggle, Icon: icons.Play},
					fwdMenuEdit:   {Label: "Edit…", Icon: icons.Edit},
					fwdMenuSep:    kit.Separator(),
					fwdMenuDelete: {Label: "Delete", Icon: icons.Delete, Danger: true},
				}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
			}

			host := panel.hosts[forward.HostID].Title()
			status, color := "Stopped", th.TextFaint

			switch {
			case st.Starting:
				status, color = "Connecting…", th.TextMuted
			case st.Tunnel != nil:
				status, color = "Active", th.Accent
			}

			return ui.Row(gtx, &fr.row, kit.RowOpts{Height: 74}, func(gtx Context) Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx Context) Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx Context) Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx Context) Dimensions {
										return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, tunnel.Label(forward))
									}),
									layout.Rigid(func(gtx Context) Dimensions {
										return layout.Inset{Left: 8}.Layout(gtx, func(gtx Context) Dimensions { return ui.Badge(gtx, kindLabels[forward.Kind], th.TextMuted) })
									}),
								)
							}),
							layout.Rigid(kit.Gap(4)),
							layout.Rigid(func(gtx Context) Dimensions {
								return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextFaint, Mono: true, MaxLines: 1}, route(forward))
							}),
							layout.Rigid(kit.Gap(4)),
							layout.Rigid(func(gtx Context) Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx Context) Dimensions { return kit.Dot(gtx, color, 6) }),
									layout.Rigid(kit.Gap(6)),
									layout.Rigid(func(gtx Context) Dimensions {
										return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextMuted, MaxLines: 1}, status+" · via "+host)
									}),
								)
							}),
						)
					}),
					layout.Rigid(kit.Gap(12)),
					layout.Rigid(func(gtx Context) Dimensions { return ui.Toggle(gtx, &fr.toggle) }),
				)
			})
		})
	})

	ui.Menu(gtx, &panel.menu)
	return dims
}

func (panel *Panel) profileHeader(gtx Context, name string) Dimensions {
	app := panel.app
	ui := app.Kit()
	th := ui.Th

	if panel.groups == nil {
		panel.groups = map[string]*widget.Clickable{}
	}

	btn := panel.groups[name]

	if btn == nil {
		btn = &widget.Clickable{}
		panel.groups[name] = btn
	}

	rules := panel.profileRules(name)
	active, auto := 0, true

	for _, forward := range rules {
		if st, ok := app.Tunnels().State(forward.ID); ok && (st.Tunnel != nil || st.Starting) {
			active++
		}

		auto = auto && forward.OnStart
	}

	if btn.Clicked(gtx) {
		for _, forward := range rules {
			if active > 0 {
				app.Tunnels().Stop(forward.ID)
			} else {
				app.Tunnels().Start(forward)
			}
		}
	}

	detail := strconv.Itoa(active) + " of " + strconv.Itoa(len(rules)) + " active"

	if auto {
		detail += " · starts on connect"
	}

	label := "Start all"

	if active > 0 {
		label = "Stop all"
	}

	return layout.Inset{Top: 14, Bottom: 6, Left: 4, Right: 4}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Weight: font.SemiBold, MaxLines: 1}, name)
					}),
					layout.Rigid(kit.Gap(2)),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextMuted, MaxLines: 1}, detail)
					}),
				)
			}),
			layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, btn, kit.Secondary, nil, label) }),
		)
	})
}

func (panel *Panel) handleMenu(app base.Host) {
	index, ok := panel.menu.Chosen()

	if !ok {
		return
	}

	forward := panel.pick

	switch index {
	case fwdMenuToggle:
		if _, running := app.Tunnels().State(forward.ID); running {
			app.Tunnels().Stop(forward.ID)
		} else {
			app.Tunnels().Start(forward)
		}
	case fwdMenuEdit:
		app.OpenIn(panel, NewEditor(app, forward))
	case fwdMenuDelete:
		app.Open(dialogs.NewConfirm(app.Kit(), "Delete this rule?", "“"+tunnel.Label(forward)+"” will stop forwarding and be removed.", "Delete", func() {
			app.Tunnels().Stop(forward.ID)
			app.Vault().DeleteForward(forward.ID)
		}))
	}
}

var forwardKinds = []string{vault.ForwardLocal, vault.ForwardRemote, vault.ForwardDynamic}

type Editor struct {
	app     base.Host
	rule    vault.Forward
	dlg     kit.Dialog
	kind    kit.Segmented
	host    kit.Select
	hostIDs []string
	names   []string

	label, bindAddr, bindPort, destHost, destPort widget.Editor
	profile                                       widget.Editor
	onStart                                       widget.Bool
	save, cancel                                  widget.Clickable
	invalid                                       bool
}

func NewEditor(app base.Host, forward vault.Forward) *Editor {
	editor := &Editor{app: app, rule: forward}
	dialogs.SingleLine(&editor.label, &editor.bindAddr, &editor.bindPort, &editor.destHost, &editor.destPort, &editor.profile)
	editor.bindPort.Filter = "0123456789"
	editor.destPort.Filter = "0123456789"

	editor.label.SetText(forward.Label)
	editor.profile.SetText(forward.Profile)
	editor.onStart.Value = forward.OnStart
	editor.bindAddr.SetText(forward.BindAddr)

	if forward.BindPort > 0 {
		editor.bindPort.SetText(strconv.Itoa(forward.BindPort))
	}

	editor.destHost.SetText(forward.DestHost)

	if forward.DestPort > 0 {
		editor.destPort.SetText(strconv.Itoa(forward.DestPort))
	}

	for index, forwardKind := range forwardKinds {
		if forwardKind == forward.Kind {
			editor.kind.Value = index
		}
	}

	for _, host := range app.Vault().Snapshot().Hosts {
		editor.hostIDs = append(editor.hostIDs, host.ID)
		editor.names = append(editor.names, host.Title())

		if host.ID == forward.HostID {
			editor.host.Value = len(editor.hostIDs) - 1
		}
	}

	return editor
}

func (editor *Editor) submit(app base.Host) bool {
	if len(editor.hostIDs) == 0 {
		return false
	}

	forward := editor.rule
	forward.Kind = forwardKinds[editor.kind.Value]
	forward.HostID = editor.hostIDs[editor.host.Value]
	forward.Label = strings.TrimSpace(editor.label.Text())
	forward.BindAddr = strings.TrimSpace(editor.bindAddr.Text())
	forward.BindPort, _ = strconv.Atoi(editor.bindPort.Text())
	forward.DestHost = strings.TrimSpace(editor.destHost.Text())
	forward.DestPort, _ = strconv.Atoi(editor.destPort.Text())
	forward.Profile = strings.TrimSpace(editor.profile.Text())
	forward.OnStart = editor.onStart.Value

	if forward.BindPort <= 0 || (forward.Kind != vault.ForwardDynamic && (forward.DestHost == "" || forward.DestPort <= 0)) {
		editor.invalid = true
		return false
	}

	if forward.Kind == vault.ForwardDynamic {
		forward.DestHost, forward.DestPort = "", 0
	}

	app.Vault().SaveForward(forward)
	return true
}

func (editor *Editor) Layout(gtx Context) bool {
	app := editor.app
	ui := app.Kit()
	th := app.Kit().Th

	if editor.save.Clicked(gtx) && editor.submit(app) {
		return true
	}

	if editor.cancel.Clicked(gtx) {
		return true
	}

	title := "New rule"

	if editor.rule.ID != "" {
		title = "Edit rule"
	}

	descs := []string{
		"Listens on your machine and forwards to the destination through the server (ssh -L).",
		"Listens on the server and forwards to a destination reachable from your machine (ssh -R).",
		"Local SOCKS5 proxy that reaches the Internet through the server (ssh -D).",
	}

	row := func(label string, content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.FormRow(gtx, label, dialogs.LabelWidth, content)
			})
		})
	}

	port := func(ed *widget.Editor, hint string) layout.Widget {
		return func(gtx Context) Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(90)
			gtx.Constraints.Max.X = gtx.Dp(90)
			return ui.Field(gtx, ed, kit.FieldOpts{Hint: hint, Invalid: editor.invalid && ed.Text() == ""})
		}
	}

	children := []layout.FlexChild{
		row("Type", func(gtx Context) Dimensions {
			return ui.Segmented(gtx, &editor.kind, []string{"Local", "Remote", "Dynamic"})
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			in := layout.Inset{Left: dialogs.LabelWidth, Bottom: 14}

			if ui.Narrow() {
				in = layout.Inset{Top: -4, Bottom: 14}
			}

			return in.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 4}, descs[editor.kind.Value])
			})
		}),
		row("Host", func(gtx Context) Dimensions {
			if len(editor.names) == 0 {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, "No saved hosts yet. Save one first, then add the rule here.")
			}

			return ui.Select(gtx, &editor.host, editor.names)
		}),
		row("Name", func(gtx Context) Dimensions {
			return ui.Field(gtx, &editor.label, kit.FieldOpts{Hint: "Production Postgres"})
		}),
		row("Listen on", func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx Context) Dimensions { return ui.Field(gtx, &editor.bindAddr, kit.FieldOpts{Hint: "127.0.0.1"}) }),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx Context) Dimensions { return ui.Muted(gtx, ":") }),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(port(&editor.bindPort, "5432")),
			)
		}),
	}

	if editor.kind.Value != 1 && !sshx.Loopback(strings.TrimSpace(editor.bindAddr.Text())) {
		children = append(children, row("", func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Danger, MaxLines: 3},
				"Other devices on your network can use this tunnel. A SOCKS tunnel has no password, so anyone who reaches it can browse through the server.")
		}))
	}

	if editor.kind.Value != 2 {
		children = append(children, row("Destination", func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.Field(gtx, &editor.destHost, kit.FieldOpts{Hint: "localhost", Invalid: editor.invalid && editor.destHost.Text() == ""})
				}),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx Context) Dimensions { return ui.Muted(gtx, ":") }),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(port(&editor.destPort, "5432")),
			)
		}))
	}

	children = append(children,
		row("Profile", func(gtx Context) Dimensions {
			return ui.Field(gtx, &editor.profile, kit.FieldOpts{Hint: "Staging databases"})
		}),
		row("", func(gtx Context) Dimensions {
			return ui.Checkbox(gtx, &editor.onStart, "Start when the host connects, through the same connection")
		}),
	)

	return ui.Dialog(gtx, &editor.dlg, kit.DialogOpts{
		Title:    title,
		Subtitle: "Send traffic for a port through one of your SSH hosts.",
		Width:    560,
		Body: func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		},
		Footer: kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &editor.cancel, kit.Ghost, nil, "Cancel") },
			func(gtx Context) Dimensions { return ui.Button(gtx, &editor.save, kit.Primary, nil, "Save") },
		),
	})
}

func (editor *Editor) Dialog() *kit.Dialog {
	return &editor.dlg
}

func New(app base.Host) *Panel {
	return &Panel{app: app}
}

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)

var kindLabels = map[string]string{
	vault.ForwardLocal:   "Local",
	vault.ForwardRemote:  "Remote",
	vault.ForwardDynamic: "SOCKS",
}

func route(forward vault.Forward) string {
	bind := forward.BindAddr

	if bind == "" {
		bind = defaultBind
	}

	if forward.Kind == vault.ForwardDynamic {
		return fmt.Sprintf("%s:%d", bind, forward.BindPort)
	}

	return fmt.Sprintf("%s:%d → %s:%d", bind, forward.BindPort, forward.DestHost, forward.DestPort)
}

const defaultBind = "127.0.0.1"

func (it item) key() string {
	if it.rule != nil {
		return it.rule.ID
	}

	return "profile:" + it.profile
}
