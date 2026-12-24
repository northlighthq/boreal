package hosts

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

const folderMenuHeight = 280

type Editor struct {
	app  base.Host
	host vault.Host
	dlg  kit.Dialog

	label, address, port, user, password, group, tags, startup, proxy, tmux, sftpDir widget.Editor
	forward, keyOnly                                                                 widget.Bool

	auth     kit.Segmented
	sftp     kit.Segmented
	agent    agentField
	key      kit.Select
	jump     kit.Select
	reveal   widget.Clickable
	showPass bool

	keyIDs  []string
	jumpIDs []string

	folderBtn   widget.Clickable
	folderMenu  kit.Menu
	folderPaths []string

	save, saveConnect widget.Clickable
	invalid           bool
	keyMissing        bool
	focused           bool
	more              widget.Clickable
	expanded          bool
	list              layout.List
}

var sftpModes = []string{vault.SFTPDefault, vault.SFTPAlways, vault.SFTPNever}

var authMethods = []string{vault.AuthPassword, vault.AuthKey, vault.AuthAgent}

func NewEditor(app base.Host, host vault.Host) *Editor {
	editor := &Editor{app: app, host: host}
	dialogs.SingleLine(&editor.label, &editor.address, &editor.port, &editor.user, &editor.password, &editor.group, &editor.tags, &editor.startup, &editor.proxy, &editor.tmux, &editor.sftpDir, &editor.agent.path)
	editor.port.Filter = "0123456789"
	editor.password.Mask = '•'

	editor.label.SetText(host.Label)
	editor.address.SetText(host.Address)

	if host.Port == 0 {
		host.Port = 22
	}

	editor.port.SetText(strconv.Itoa(host.Port))
	editor.user.SetText(host.Username)
	editor.password.SetText(host.Password)
	editor.group.SetText(host.Group)
	editor.tags.SetText(strings.Join(host.Tags, ", "))
	editor.startup.SetText(host.StartupCommand)
	editor.forward.Value = host.ForwardAgent
	editor.proxy.SetText(host.ProxyCommand)
	editor.tmux.SetText(host.Tmux)
	editor.sftpDir.SetText(host.SFTPDir)
	editor.sftp.Value = max(0, slices.Index(sftpModes, host.SFTP))
	editor.keyOnly.Value = host.IdentitiesOnly
	editor.agent.path.SetText(host.Agent)
	editor.agent.load(host.AgentKey)

	editor.auth.Value = 2

	for index, authMethod := range authMethods {
		if authMethod == host.Auth {
			editor.auth.Value = index
		}
	}

	if host.ID == "" {
		editor.auth.Value = 0
	}

	data := app.Vault().Snapshot()
	editor.keyIDs = []string{""}

	for _, stored := range data.Keys {
		editor.keyIDs = append(editor.keyIDs, stored.ID)

		if stored.ID == host.KeyID {
			editor.key.Value = len(editor.keyIDs) - 1
		}
	}

	editor.jumpIDs = []string{""}

	for _, candidate := range data.Hosts {
		if candidate.ID == host.ID {
			continue
		}

		editor.jumpIDs = append(editor.jumpIDs, candidate.ID)

		if candidate.ID == host.JumpID {
			editor.jump.Value = len(editor.jumpIDs) - 1
		}
	}

	editor.expanded = host.Group != "" || len(host.Tags) > 0 || host.JumpID != "" || host.StartupCommand != "" || host.ForwardAgent || host.ProxyCommand != "" || host.Tmux != "" || host.SFTP != vault.SFTPDefault || host.SFTPDir != ""
	editor.list.Axis = layout.Vertical
	return editor
}

func (editor *Editor) collect() (vault.Host, bool) {
	host := editor.host
	host.Label = strings.TrimSpace(editor.label.Text())
	host.Address = strings.TrimSpace(editor.address.Text())
	host.Port, _ = strconv.Atoi(editor.port.Text())
	host.Username = strings.TrimSpace(editor.user.Text())
	host.Auth = authMethods[editor.auth.Value]
	host.Password = ""

	if host.Auth == vault.AuthPassword {
		host.Password = editor.password.Text()
	}

	host.KeyID = ""

	if host.Auth == vault.AuthKey {
		host.KeyID = editor.keyIDs[editor.key.Value]
	}

	host.JumpID = editor.jumpIDs[editor.jump.Value]
	host.StartupCommand = strings.TrimSpace(editor.startup.Text())
	host.ForwardAgent = editor.forward.Value
	host.Tmux = strings.TrimSpace(editor.tmux.Text())
	host.SFTP = sftpModes[editor.sftp.Value]
	host.SFTPDir = strings.TrimSpace(editor.sftpDir.Text())
	host.ProxyCommand = ""

	if host.JumpID == "" {
		host.ProxyCommand = strings.TrimSpace(editor.proxy.Text())
	}

	host.IdentitiesOnly = host.Auth == vault.AuthKey && editor.keyOnly.Value
	host.Agent = strings.TrimSpace(editor.agent.path.Text())
	host.AgentKey = ""

	if host.Auth == vault.AuthAgent {
		host.AgentKey = editor.agent.chosen()
	}
	host.Group = vault.CleanFolder(editor.group.Text())
	host.Tags = nil

	for _, text := range strings.Split(editor.tags.Text(), ",") {
		if text = strings.TrimSpace(text); text != "" {
			host.Tags = append(host.Tags, text)
		}
	}

	if host.Address == "" || host.Username == "" || !sshx.LocalAgentPath(host.Agent) {
		return host, false
	}

	if host.Auth == vault.AuthKey && host.KeyID == "" {
		editor.keyMissing = true
		return host, false
	}

	if host.Port <= 0 || host.Port > 65535 {
		host.Port = 22
	}

	return host, true
}

func (editor *Editor) submit(app base.Host, connect bool) bool {
	host, ok := editor.collect()

	if !ok {
		editor.invalid = true
		return false
	}

	if cur, ok := app.Vault().Host(host.ID); ok {
		host.OS = cur.OS
	}

	saved, err := app.Vault().SaveHost(host)

	if err != nil {
		app.Toasts().Error("Couldn't save", err.Error())
		return false
	}

	if connect {
		app.Connect(saved)
	}

	return true
}

func (editor *Editor) Layout(gtx Context) bool {
	app := editor.app
	ui := app.Kit()
	th := app.Kit().Th

	if editor.save.Clicked(gtx) && editor.submit(app, false) {
		return true
	}

	if editor.saveConnect.Clicked(gtx) && editor.submit(app, true) {
		return true
	}

	if editor.reveal.Clicked(gtx) {
		editor.showPass = !editor.showPass
		editor.password.Mask = '•'

		if editor.showPass {
			editor.password.Mask = 0
		}
	}

	for _, ed := range []*widget.Editor{&editor.label, &editor.address, &editor.port, &editor.user, &editor.password, &editor.group, &editor.tags, &editor.startup, &editor.proxy, &editor.tmux, &editor.sftpDir, &editor.agent.path} {
		for {
			ev, ok := ed.Update(gtx)

			if !ok {
				break
			}

			if _, ok := ev.(widget.ChangeEvent); ok && ed == &editor.agent.path {
				editor.agent.load(editor.agent.chosen())
			}

			if _, ok := ev.(widget.SubmitEvent); ok && editor.submit(app, false) {
				return true
			}
		}
	}

	if !editor.focused {
		gtx.Execute(key.FocusCmd{Tag: &editor.address})

		if editor.host.ID != "" {
			gtx.Execute(key.FocusCmd{Tag: &editor.label})
		}

		editor.focused = true
	}

	title := "New host"

	if editor.host.ID != "" {
		title = "Edit host"
	}

	keyNames := []kit.Option{{Label: "Choose a key…"}}
	jumpNames := []string{"None (direct connection)"}
	data := app.Vault().Snapshot()

	for _, id := range editor.keyIDs[1:] {
		for _, kk := range data.Keys {
			if kk.ID == id {
				keyNames = append(keyNames, kit.Option{Label: kk.Label + "  ·  " + strings.ToUpper(strings.TrimPrefix(kk.Type, "ssh-")), Icon: icons.Key})
			}
		}
	}

	for _, id := range editor.jumpIDs[1:] {
		for _, host := range data.Hosts {
			if host.ID == id {
				jumpNames = append(jumpNames, host.Title())
			}
		}
	}

	for len(keyNames) < len(editor.keyIDs) {
		keyNames = append(keyNames, kit.Option{Label: "?", Icon: icons.Key})
	}

	for len(jumpNames) < len(editor.jumpIDs) {
		jumpNames = append(jumpNames, "?")
	}

	field := func(label string, content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions {
						if label == "" {
							return Dimensions{}
						}

						return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
							return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, Weight: font.Medium}, label)
						})
					}),
					layout.Rigid(content),
				)
			})
		})
	}

	card := func(_ string, rows ...layout.FlexChild) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})
	}

	if editor.more.Clicked(gtx) {
		editor.expanded = !editor.expanded
	}

	connection := card("Connection",
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, func(gtx Context) Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, field("Address", func(gtx Context) Dimensions {
						return ui.Field(gtx, &editor.address, kit.FieldOpts{Hint: "example.com or 10.0.0.5", Invalid: editor.invalid && strings.TrimSpace(editor.address.Text()) == ""})
					}))
				}),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx Context) Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(72), gtx.Dp(72)
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, field("Port", func(gtx Context) Dimensions {
						return ui.Field(gtx, &editor.port, kit.FieldOpts{Hint: "22"})
					}))
				}),
			)
		}),
		field("Username", func(gtx Context) Dimensions {
			return ui.Field(gtx, &editor.user, kit.FieldOpts{Hint: "e.g. root", Invalid: editor.invalid && strings.TrimSpace(editor.user.Text()) == ""})
		}),
		field("Label", func(gtx Context) Dimensions {
			return ui.Field(gtx, &editor.label, kit.FieldOpts{Hint: "Display name (optional)"})
		}),
	)

	if editor.auth.Value == 1 && editor.key.Value == 0 && len(editor.keyIDs) > 1 {
		editor.key.Value = 1
	}

	if editor.key.Value != 0 {
		editor.keyMissing = false
	}

	authRows := []layout.FlexChild{
		field("Sign in with", func(gtx Context) Dimensions {
			return ui.Segmented(gtx, &editor.auth, []string{"Password", "SSH key", "Agent"})
		}),
	}

	switch editor.auth.Value {
	case 0:
		authRows = append(authRows, field("Password", func(gtx Context) Dimensions {
			ic := icons.Visibility

			if editor.showPass {
				ic = icons.VisibilityOff
			}

			return ui.Field(gtx, &editor.password, kit.FieldOpts{
				Hint: "Leave empty to ask when connecting",
				Trailing: func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &editor.reveal, ic, false, 22, 16, th.TextMuted)
				},
			})
		}))
	case 1:
		authRows = append(authRows, field("Key", func(gtx Context) Dimensions {
			if len(keyNames) == 1 {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, "No keys yet. Add one in Keychain (Alt+2).")
			}

			if !editor.keyMissing {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions { return ui.SelectOptions(gtx, &editor.key, keyNames) }),
					layout.Rigid(kit.Gap(8)),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Checkbox(gtx, &editor.keyOnly, "Only offer this key, not the ones in the agent")
					}),
				)
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return ui.SelectOptions(gtx, &editor.key, keyNames) }),
				layout.Rigid(kit.Gap(6)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Danger}, "Choose the key to use.")
				}),
			)
		}))
	case 2:
		authRows = append(authRows, editor.agentRows(field)...)
	}

	moreToggle := layout.Rigid(func(gtx Context) Dimensions {
		return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx Context) Dimensions {
			return editor.more.Layout(gtx, func(gtx Context) Dimensions {
				hv := ui.Hover(gtx, kit.Key(&editor.more, 0), editor.more.Hovered())
				fg := kit.Lerp(th.TextMuted, th.Text, hv)
				ic := icons.ChevronRight

				if editor.expanded {
					ic = icons.ExpandMore
				}

				return layout.Inset{Left: 4, Top: 4, Bottom: 4}.Layout(gtx, func(gtx Context) Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions { return ic.Layout(gtx, 16, fg) }),
						layout.Rigid(kit.Gap(6)),
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.Label(gtx, kit.TextStyle{Color: fg, Weight: font.Medium}, "More options")
						}),
					)
				})
			})
		})
	})

	children := []layout.FlexChild{connection, card("Authentication", authRows...), moreToggle}

	if editor.expanded {
		children = append(children,
			card("Organization",
				field("Folder", editor.folderField),
				field("Tags", func(gtx Context) Dimensions { return ui.Field(gtx, &editor.tags, kit.FieldOpts{Hint: "web, db"}) }),
			),
			card("Advanced",
				field("Jump host", func(gtx Context) Dimensions { return ui.Select(gtx, &editor.jump, jumpNames) }),
				field("Proxy command", func(gtx Context) Dimensions {
					if editor.jump.Value != 0 {
						return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 2}, "Not used while a jump host is set.")
					}

					return ui.Field(gtx, &editor.proxy, kit.FieldOpts{Hint: "e.g. cloudflared access ssh --hostname %h", Mono: true})
				}),
				field("tmux session", func(gtx Context) Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.Field(gtx, &editor.tmux, kit.FieldOpts{Hint: "e.g. main", Mono: true})
						}),
						layout.Rigid(kit.Gap(4)),
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, "Attaches to this tmux session, or creates it, so a reconnect brings back where you were. Run on connect only runs when the session is created. Leave empty for a plain shell.")
						}),
					)
				}),
				field("Run on connect", func(gtx Context) Dimensions {
					return ui.Field(gtx, &editor.startup, kit.FieldOpts{Hint: "e.g. cd /srv/app", Mono: true})
				}),
				field("SFTP on connect", func(gtx Context) Dimensions {
					return ui.Segmented(gtx, &editor.sftp, []string{"Default", "Always", "Never"})
				}),
				field("SFTP folder", func(gtx Context) Dimensions {
					return ui.Field(gtx, &editor.sftpDir, kit.FieldOpts{Hint: "e.g. /var/www (home if empty)", Mono: true})
				}),
				field("", func(gtx Context) Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions { return ui.Checkbox(gtx, &editor.forward, "Forward my SSH agent") }),
						layout.Rigid(kit.Gap(4)),
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, "Lets this server use your local keys. Only for servers you trust.")
						}),
					)
				}),
			),
		)
	}

	preview := strings.TrimSpace(editor.user.Text())

	if addr := strings.TrimSpace(editor.address.Text()); addr != "" {
		if preview != "" {
			preview += "@"
		}

		preview += addr
	}

	closed := ui.Dialog(gtx, &editor.dlg, kit.DialogOpts{
		Title: title,
		Width: 560,
		Body: func(gtx Context) Dimensions {
			return editor.list.Layout(gtx, 1, func(gtx Context, _ int) Dimensions {
				all := append([]layout.FlexChild{layout.Rigid(func(gtx Context) Dimensions {
					return layout.Inset{Bottom: 18}.Layout(gtx, func(gtx Context) Dimensions {
						if preview == "" {
							return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, "Fill in the address and username to connect.")
						}

						return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, Mono: true, MaxLines: 1}, preview)
					})
				})}, children...)
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, all...)
			})
		},
		Footer: kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &editor.save, kit.Ghost, nil, "Save") },
			func(gtx Context) Dimensions {
				return ui.Button(gtx, &editor.saveConnect, kit.Primary, icons.Play, "Save and connect")
			},
		),
	})
	return closed
}

func (editor *Editor) folderField(gtx Context) Dimensions {
	ui := editor.app.Kit()

	if index, ok := editor.folderMenu.Chosen(); ok && index < len(editor.folderPaths) {
		editor.group.SetText(editor.folderPaths[index])
	}

	if editor.folderBtn.Clicked(gtx) {
		editor.openFolderMenu(gtx)
	}

	dims := ui.Field(gtx, &editor.group, kit.FieldOpts{
		Hint: "Production/Web",
		Trailing: func(gtx Context) Dimensions {
			return ui.IconButtonSized(gtx, &editor.folderBtn, icons.ExpandMore, false, 22, 16, ui.Th.TextMuted)
		},
	})

	editor.folderMenu.Width = unit.Dp(float32(dims.Size.X) / gtx.Metric.PxPerDp)
	ui.Menu(gtx, &editor.folderMenu)
	return dims
}

func (editor *Editor) openFolderMenu(gtx Context) {
	ui := editor.app.Kit()
	current := vault.CleanFolder(editor.group.Text())
	editor.folderPaths = append(editor.folderPaths[:0], "")
	items := []kit.MenuItem{{Label: "No folder", Icon: icons.HomeOutline, Checked: current == ""}}

	for _, allFolder := range editor.app.Vault().Snapshot().AllFolders() {
		editor.folderPaths = append(editor.folderPaths, allFolder)
		items = append(items, kit.MenuItem{Label: vault.FolderName(allFolder), Icon: icons.FolderOutline, Checked: allFolder == current, Depth: strings.Count(allFolder, vault.FolderSep)})
	}

	editor.folderMenu.MaxHeight = folderMenuHeight
	editor.folderMenu.Open(items, image.Pt(0, gtx.Dp(ui.Th.FieldHeight)+gtx.Dp(2)))
}

func (editor *Editor) Dialog() *kit.Dialog {
	return &editor.dlg
}

func Defaults() vault.Host {
	return vault.Host{Port: 22, Auth: vault.AuthPassword}
}

func (editor *Editor) SetAuth(method int) {
	editor.auth.Value = method
}

func (editor *Editor) KeyIndex() int {
	return editor.key.Value
}
