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
	h     base.Host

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

func (p *Panel) Title() string     { return "Port Forwarding" }
func (p *Panel) Icon() *icons.Icon { return icons.ArrowsOutline }
func (p *Panel) Side() base.Side   { return base.Right }
func (p *Panel) Shortcut() string  { return "Alt+3" }

func (p *Panel) Refresh() {
	a := p.h
	d := a.Vault().Snapshot()
	p.rules = d.Forwards
	p.items = group(p.rules)
	p.hosts = map[string]vault.Host{}

	for _, h := range d.Hosts {
		p.hosts[h.ID] = h
	}
}

func group(rules []vault.Forward) []item {
	var out []item
	byProfile := map[string][]int{}
	var names []string

	for i := range rules {
		name := rules[i].Profile

		if name == "" {
			out = append(out, item{rule: &rules[i]})
			continue
		}

		if _, ok := byProfile[name]; !ok {
			names = append(names, name)
		}

		byProfile[name] = append(byProfile[name], i)
	}

	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })

	for _, name := range names {
		out = append(out, item{profile: name})

		for _, i := range byProfile[name] {
			out = append(out, item{rule: &rules[i]})
		}
	}

	return out
}

func (p *Panel) profileRules(name string) []vault.Forward {
	var out []vault.Forward

	for _, r := range p.rules {
		if r.Profile == name {
			out = append(out, r)
		}
	}

	return out
}

func (p *Panel) Actions(gtx C) D {
	a := p.h

	if p.add.Clicked(gtx) {
		a.OpenIn(p, NewEditor(a, vault.Forward{Kind: vault.ForwardLocal}))
	}

	return a.Kit().IconButtonSized(gtx, &p.add, icons.Add, false, 26, 18, a.Kit().Th.TextMuted)
}

func (p *Panel) Body(gtx C) D {
	defer p.enter.Ready()

	a := p.h
	k := a.Kit()
	th := a.Kit().Th

	if p.rows == nil {
		p.rows = map[string]*fwdRow{}
	}

	p.handleMenu(a)

	if len(p.rules) == 0 {
		if p.emptyAdd.Clicked(gtx) {
			a.OpenIn(p, NewEditor(a, vault.Forward{Kind: vault.ForwardLocal}))
		}

		return a.Kit().EmptyState(gtx, icons.Forward, "No rules",
			"Create local or remote tunnels, or a SOCKS5 proxy, through your hosts.",
			func(gtx C) D { return k.Button(gtx, &p.emptyAdd, kit.Secondary, icons.Add, "New rule") },
		)
	}

	shown := kit.Track(&p.enter, p.items, item.key)
	dims := k.List(gtx, &p.list, len(shown), func(gtx C, i int) D {
		return p.enter.Layout(gtx, shown[i].key(), func(gtx C) D {
			if shown[i].rule == nil {
				return p.profileHeader(gtx, shown[i].profile)
			}

			r := *shown[i].rule
			fr := p.rows[r.ID]

			if fr == nil {
				fr = &fwdRow{}
				p.rows[r.ID] = fr
			}

			st, running := a.Tunnels().State(r.ID)
			fr.toggle.Value = running && (st.Tunnel != nil || st.Starting)

			if fr.toggle.Update(gtx) {
				if fr.toggle.Value {
					a.Tunnels().Start(r)
				} else {
					a.Tunnels().Stop(r.ID)
				}
			}

			if ev := fr.row.Update(gtx); ev.Context {
				p.pick = r
				toggle := "Start"

				if running {
					toggle = "Stop"
				}

				p.menu.Open([]kit.MenuItem{
					fwdMenuToggle: {Label: toggle, Icon: icons.Play},
					fwdMenuEdit:   {Label: "Edit…", Icon: icons.Edit},
					fwdMenuSep:    kit.Separator(),
					fwdMenuDelete: {Label: "Delete", Icon: icons.Delete, Danger: true},
				}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
			}

			host := p.hosts[r.HostID].Title()
			status, color := "Stopped", th.TextFaint

			switch {
			case st.Starting:
				status, color = "Connecting…", th.TextMuted
			case st.Tunnel != nil:
				status, color = "Active", th.Accent
			}

			return k.Row(gtx, &fr.row, kit.RowOpts{Height: 74}, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx C) D {
										return k.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, tunnel.Label(r))
									}),
									layout.Rigid(func(gtx C) D {
										return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D { return k.Badge(gtx, kindLabels[r.Kind], th.TextMuted) })
									}),
								)
							}),
							layout.Rigid(kit.Gap(4)),
							layout.Rigid(func(gtx C) D {
								return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextFaint, Mono: true, MaxLines: 1}, route(r))
							}),
							layout.Rigid(kit.Gap(4)),
							layout.Rigid(func(gtx C) D {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx C) D { return kit.Dot(gtx, color, 6) }),
									layout.Rigid(kit.Gap(6)),
									layout.Rigid(func(gtx C) D {
										return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextMuted, MaxLines: 1}, status+" · via "+host)
									}),
								)
							}),
						)
					}),
					layout.Rigid(kit.Gap(12)),
					layout.Rigid(func(gtx C) D { return k.Toggle(gtx, &fr.toggle) }),
				)
			})
		})
	})

	k.Menu(gtx, &p.menu)
	return dims
}

func (p *Panel) profileHeader(gtx C, name string) D {
	a := p.h
	k := a.Kit()
	th := k.Th

	if p.groups == nil {
		p.groups = map[string]*widget.Clickable{}
	}

	btn := p.groups[name]

	if btn == nil {
		btn = &widget.Clickable{}
		p.groups[name] = btn
	}

	rules := p.profileRules(name)
	active, auto := 0, true

	for _, r := range rules {
		if st, ok := a.Tunnels().State(r.ID); ok && (st.Tunnel != nil || st.Starting) {
			active++
		}

		auto = auto && r.OnStart
	}

	if btn.Clicked(gtx) {
		for _, r := range rules {
			if active > 0 {
				a.Tunnels().Stop(r.ID)
			} else {
				a.Tunnels().Start(r)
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

	return layout.Inset{Top: 14, Bottom: 6, Left: 4, Right: 4}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Weight: font.SemiBold, MaxLines: 1}, name) }),
					layout.Rigid(kit.Gap(2)),
					layout.Rigid(func(gtx C) D {
						return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextMuted, MaxLines: 1}, detail)
					}),
				)
			}),
			layout.Rigid(func(gtx C) D { return k.Button(gtx, btn, kit.Secondary, nil, label) }),
		)
	})
}

func (p *Panel) handleMenu(a base.Host) {
	i, ok := p.menu.Chosen()

	if !ok {
		return
	}

	r := p.pick

	switch i {
	case fwdMenuToggle:
		if _, running := a.Tunnels().State(r.ID); running {
			a.Tunnels().Stop(r.ID)
		} else {
			a.Tunnels().Start(r)
		}
	case fwdMenuEdit:
		a.OpenIn(p, NewEditor(a, r))
	case fwdMenuDelete:
		a.Open(dialogs.NewConfirm(a.Kit(), "Delete this rule?", "“"+tunnel.Label(r)+"” will stop forwarding and be removed.", "Delete", func() {
			a.Tunnels().Stop(r.ID)
			a.Vault().DeleteForward(r.ID)
		}))
	}
}

var forwardKinds = []string{vault.ForwardLocal, vault.ForwardRemote, vault.ForwardDynamic}

type Editor struct {
	h       base.Host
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

func NewEditor(a base.Host, r vault.Forward) *Editor {
	e := &Editor{h: a, rule: r}
	dialogs.SingleLine(&e.label, &e.bindAddr, &e.bindPort, &e.destHost, &e.destPort, &e.profile)
	e.bindPort.Filter = "0123456789"
	e.destPort.Filter = "0123456789"

	e.label.SetText(r.Label)
	e.profile.SetText(r.Profile)
	e.onStart.Value = r.OnStart
	e.bindAddr.SetText(r.BindAddr)

	if r.BindPort > 0 {
		e.bindPort.SetText(strconv.Itoa(r.BindPort))
	}

	e.destHost.SetText(r.DestHost)

	if r.DestPort > 0 {
		e.destPort.SetText(strconv.Itoa(r.DestPort))
	}

	for i, k := range forwardKinds {
		if k == r.Kind {
			e.kind.Value = i
		}
	}

	for _, h := range a.Vault().Snapshot().Hosts {
		e.hostIDs = append(e.hostIDs, h.ID)
		e.names = append(e.names, h.Title())

		if h.ID == r.HostID {
			e.host.Value = len(e.hostIDs) - 1
		}
	}

	return e
}

func (e *Editor) submit(a base.Host) bool {
	if len(e.hostIDs) == 0 {
		return false
	}

	r := e.rule
	r.Kind = forwardKinds[e.kind.Value]
	r.HostID = e.hostIDs[e.host.Value]
	r.Label = strings.TrimSpace(e.label.Text())
	r.BindAddr = strings.TrimSpace(e.bindAddr.Text())
	r.BindPort, _ = strconv.Atoi(e.bindPort.Text())
	r.DestHost = strings.TrimSpace(e.destHost.Text())
	r.DestPort, _ = strconv.Atoi(e.destPort.Text())
	r.Profile = strings.TrimSpace(e.profile.Text())
	r.OnStart = e.onStart.Value

	if r.BindPort <= 0 || (r.Kind != vault.ForwardDynamic && (r.DestHost == "" || r.DestPort <= 0)) {
		e.invalid = true
		return false
	}

	if r.Kind == vault.ForwardDynamic {
		r.DestHost, r.DestPort = "", 0
	}

	a.Vault().SaveForward(r)
	return true
}

func (e *Editor) Layout(gtx C) bool {
	a := e.h
	k := a.Kit()
	th := a.Kit().Th

	if e.save.Clicked(gtx) && e.submit(a) {
		return true
	}

	if e.cancel.Clicked(gtx) {
		return true
	}

	title := "New rule"

	if e.rule.ID != "" {
		title = "Edit rule"
	}

	descs := []string{
		"Listens on your machine and forwards to the destination through the server (ssh -L).",
		"Listens on the server and forwards to a destination reachable from your machine (ssh -R).",
		"Local SOCKS5 proxy that reaches the Internet through the server (ssh -D).",
	}

	row := func(label string, w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx C) D {
				return k.FormRow(gtx, label, dialogs.LabelWidth, w)
			})
		})
	}

	port := func(ed *widget.Editor, hint string) layout.Widget {
		return func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Dp(90)
			gtx.Constraints.Max.X = gtx.Dp(90)
			return k.Field(gtx, ed, kit.FieldOpts{Hint: hint, Invalid: e.invalid && ed.Text() == ""})
		}
	}

	children := []layout.FlexChild{
		row("Type", func(gtx C) D { return k.Segmented(gtx, &e.kind, []string{"Local", "Remote", "Dynamic"}) }),
		layout.Rigid(func(gtx C) D {
			in := layout.Inset{Left: dialogs.LabelWidth, Bottom: 14}

			if k.Narrow() {
				in = layout.Inset{Top: -4, Bottom: 14}
			}

			return in.Layout(gtx, func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 4}, descs[e.kind.Value])
			})
		}),
		row("Host", func(gtx C) D {
			if len(e.names) == 0 {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, "No saved hosts yet. Save one first, then add the rule here.")
			}

			return k.Select(gtx, &e.host, e.names)
		}),
		row("Name", func(gtx C) D { return k.Field(gtx, &e.label, kit.FieldOpts{Hint: "Production Postgres"}) }),
		row("Listen on", func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D { return k.Field(gtx, &e.bindAddr, kit.FieldOpts{Hint: "127.0.0.1"}) }),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx C) D { return k.Muted(gtx, ":") }),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(port(&e.bindPort, "5432")),
			)
		}),
	}

	if e.kind.Value != 1 && !sshx.Loopback(strings.TrimSpace(e.bindAddr.Text())) {
		children = append(children, row("", func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Danger, MaxLines: 3},
				"Other devices on your network can use this tunnel. A SOCKS tunnel has no password, so anyone who reaches it can browse through the server.")
		}))
	}

	if e.kind.Value != 2 {
		children = append(children, row("Destination", func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return k.Field(gtx, &e.destHost, kit.FieldOpts{Hint: "localhost", Invalid: e.invalid && e.destHost.Text() == ""})
				}),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx C) D { return k.Muted(gtx, ":") }),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(port(&e.destPort, "5432")),
			)
		}))
	}

	children = append(children,
		row("Profile", func(gtx C) D {
			return k.Field(gtx, &e.profile, kit.FieldOpts{Hint: "Staging databases"})
		}),
		row("", func(gtx C) D {
			return k.Checkbox(gtx, &e.onStart, "Start when the host connects, through the same connection")
		}),
	)

	return k.Dialog(gtx, &e.dlg, kit.DialogOpts{
		Title:    title,
		Subtitle: "Send traffic for a port through one of your SSH hosts.",
		Width:    560,
		Body: func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		},
		Footer: kit.Buttons(
			func(gtx C) D { return k.Button(gtx, &e.cancel, kit.Ghost, nil, "Cancel") },
			func(gtx C) D { return k.Button(gtx, &e.save, kit.Primary, nil, "Save") },
		),
	})
}

func (e *Editor) Dialog() *kit.Dialog {
	return &e.dlg
}

func New(h base.Host) *Panel {
	return &Panel{h: h}
}

type (
	C = base.C
	D = base.D
)

var kindLabels = map[string]string{
	vault.ForwardLocal:   "Local",
	vault.ForwardRemote:  "Remote",
	vault.ForwardDynamic: "SOCKS",
}

func route(r vault.Forward) string {
	bind := r.BindAddr

	if bind == "" {
		bind = defaultBind
	}

	if r.Kind == vault.ForwardDynamic {
		return fmt.Sprintf("%s:%d", bind, r.BindPort)
	}

	return fmt.Sprintf("%s:%d → %s:%d", bind, r.BindPort, r.DestHost, r.DestPort)
}

const defaultBind = "127.0.0.1"

func (it item) key() string {
	if it.rule != nil {
		return it.rule.ID
	}

	return "profile:" + it.profile
}
