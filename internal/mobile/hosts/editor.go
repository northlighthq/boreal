package hosts

import (
	"image/color"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gioui.org/io/key"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/mobile/keys"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

const (
	authPassword = iota
	authKey
)

var authLabels = []string{"Password", "SSH key"}

const agentNote = "This host signs in with the SSH agent on your computer. Choose Password or SSH key to sign in from this phone."

type Editor struct {
	app   ui.Host
	host  vault.Host
	isNew bool

	label     widget.Editor
	address   widget.Editor
	port      widget.Editor
	user      widget.Editor
	password  widget.Editor
	folder    widget.Editor
	startup   widget.Editor
	auth      ui.Segmented
	startAuth int
	authSet   bool
	keyID     string
	keyRows   map[string]*widget.Clickable
	reveal    widget.Clickable
	shown     bool

	save   widget.Clickable
	remove widget.Clickable
	list   widget.List
	tried  bool
}

func NewEditor(app ui.Host, host vault.Host) *Editor {
	editor := &Editor{app: app, host: host, isNew: host.ID == "", keyID: host.KeyID, keyRows: map[string]*widget.Clickable{}}
	ui.SetupField(&editor.label, key.HintAny, false)
	ui.SetupField(&editor.address, key.HintURL, false)
	ui.SetupField(&editor.port, key.HintNumeric, false)
	ui.SetupField(&editor.user, key.HintEmail, false)
	ui.SetupField(&editor.password, key.HintPassword, true)
	ui.SetupField(&editor.folder, key.HintAny, false)
	ui.SetupField(&editor.startup, key.HintPassword, false)

	editor.label.SetText(host.Label)
	editor.address.SetText(host.Address)
	editor.user.SetText(host.Username)
	editor.password.SetText(host.Password)
	editor.folder.SetText(host.Group)
	editor.startup.SetText(host.StartupCommand)

	if host.Port != 0 && host.Port != 22 {
		editor.port.SetText(strconv.Itoa(host.Port))
	}

	if host.Auth == vault.AuthKey {
		editor.auth.Value = authKey
	}

	editor.startAuth = editor.auth.Value
	return editor
}

func (editor *Editor) keepsAgent() bool {
	return editor.host.Auth == vault.AuthAgent && !editor.authSet && editor.password.Text() == editor.host.Password
}

func authFor(keepAgent bool, choice int, keyID, password string) (string, string, string) {
	switch {
	case keepAgent:
		return vault.AuthAgent, "", ""
	case choice == authKey:
		return vault.AuthKey, keyID, ""
	}

	return vault.AuthPassword, "", password
}

func (editor *Editor) Title() string {
	if editor.isNew {
		return "New host"
	}

	return "Edit host"
}

func (editor *Editor) Actions() []ui.Action {
	return []ui.Action{{Name: "Save", Icon: icons.Check, Click: &editor.save, Do: editor.submit, Primary: true}}
}

func (editor *Editor) Layout(gtx Context) Dimensions {
	toolkit := editor.app.Kit()
	th := toolkit.Th

	if editor.reveal.Clicked(gtx) {
		editor.shown = !editor.shown

		if editor.shown {
			editor.password.Mask = 0
		} else {
			editor.password.Mask = '•'
		}
	}

	if editor.remove.Clicked(gtx) {
		confirmDelete(editor.app, editor.host, editor.app.Pop)
	}

	if editor.auth.Value != editor.startAuth {
		editor.authSet = true
	}

	saved := editor.app.Data().Keys
	addrErr := editor.tried && editor.addressError()
	portErr := editor.portError()
	userErr := editor.userError()
	keyErr := editor.tried && editor.keyError(saved)

	for _, kk := range saved {
		if button := editor.keyRows[kk.ID]; button != nil && button.Clicked(gtx) {
			editor.keyID = kk.ID
		}
	}

	connection := func(gtx Context) Dimensions {
		return ui.Section(gtx, toolkit, "Connection",
			func(gtx Context) Dimensions {
				return ui.FormRow(gtx, toolkit, "Name", &editor.label, ui.FormOpts{Hint: "Production web"})
			},
			func(gtx Context) Dimensions {
				return ui.FormRow(gtx, toolkit, "Address", &editor.address, ui.FormOpts{Hint: "server.example.com", Mono: true, Invalid: addrErr})
			},
			func(gtx Context) Dimensions {
				return ui.FormRow(gtx, toolkit, "Port", &editor.port, ui.FormOpts{Hint: "22", Mono: true, Invalid: portErr})
			},
			func(gtx Context) Dimensions {
				return ui.FormRow(gtx, toolkit, "Username", &editor.user, ui.FormOpts{Hint: "root", Mono: true, Invalid: userErr})
			},
		)
	}

	signIn := []ui.Widget{func(gtx Context) Dimensions { return editor.auth.Layout(gtx, toolkit, authLabels) }}

	if editor.keepsAgent() {
		signIn = append(signIn, func(gtx Context) Dimensions { return ui.Caption(gtx, toolkit, agentNote) })
	}

	if editor.auth.Value == authPassword {
		signIn = append(signIn, func(gtx Context) Dimensions {
			ic := icons.Visibility

			if editor.shown {
				ic = icons.VisibilityOff
			}

			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.FormRow(gtx, toolkit, "Password", &editor.password, ui.FormOpts{
						Hint: "Ask each time",
						Trailing: func(gtx Context) Dimensions {
							return ui.IconButton(gtx, toolkit, &editor.reveal, ic, "Show or hide the password", th.TextMuted)
						},
					})
				},
			)
		})
	} else {
		signIn = append(signIn, func(gtx Context) Dimensions { return editor.keyPicker(gtx, saved) })
	}

	children := []ui.Widget{connection}

	switch {
	case addrErr:
		children = append(children, func(gtx Context) Dimensions { return ui.Caption(gtx, toolkit, "Enter the server's address or name.") })
	case portErr:
		children = append(children, func(gtx Context) Dimensions { return ui.Caption(gtx, toolkit, "Use a port between 1 and 65535.") })
	case userErr:
		children = append(children, func(gtx Context) Dimensions { return ui.Caption(gtx, toolkit, "Usernames can't contain spaces.") })
	}

	if keyErr {
		signIn = append(signIn, func(gtx Context) Dimensions {
			return ui.Caption(gtx, toolkit, "Choose the key this host signs in with.")
		})
	}

	children = append(children,
		func(gtx Context) Dimensions { return ui.Group(gtx, toolkit, "Sign in", signIn...) },
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "Options",
				func(gtx Context) Dimensions {
					return ui.FormRow(gtx, toolkit, "Folder", &editor.folder, ui.FormOpts{Hint: "None"})
				},
				func(gtx Context) Dimensions {
					return ui.FormRow(gtx, toolkit, "On connect", &editor.startup, ui.FormOpts{Hint: "cd /srv/app", Mono: true})
				},
			)
		},
	)

	if !editor.isNew {
		children = append(children, func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.ActionRow(gtx, toolkit, &editor.remove, icons.Delete, "Delete host", ui.Destructive)
				},
			)
		})
	}

	return ui.Page(gtx, &editor.list, children...)
}

func (editor *Editor) keyPicker(gtx Context, saved []vault.Key) Dimensions {
	toolkit := editor.app.Kit()
	th := toolkit.Th

	if len(saved) == 0 {
		return ui.Caption(gtx, toolkit, "There are no SSH keys yet. Create or import one in the Keys tab, then pick it here.")
	}

	rows := make([]ui.Widget, len(saved))

	for index, kk := range saved {
		clk := editor.keyRows[kk.ID]

		if clk == nil {
			clk = new(widget.Clickable)
			editor.keyRows[kk.ID] = clk
		}

		rows[index] = func(gtx Context) Dimensions {
			return ui.Row(gtx, toolkit, clk, ui.RowOpts{
				Lead:     ui.TileFor(toolkit, icons.LucideKey, color.NRGBA{}),
				Title:    kk.Label,
				Subtitle: keys.KeyType(kk),
				Trailing: func(gtx Context) Dimensions {
					if kk.ID != editor.keyID {
						return Dimensions{}
					}

					return icons.Check.Layout(gtx, 22, th.Accent)
				},
			})
		}
	}

	return ui.Section(gtx, toolkit, "Key", rows...)
}

func (editor *Editor) portError() bool {
	text := strings.TrimSpace(editor.port.Text())

	if text == "" {
		return false
	}

	number, err := strconv.Atoi(text)
	return err != nil || number < 1 || number > 65535
}

func (editor *Editor) addressError() bool {
	text := strings.TrimSpace(editor.address.Text())
	return text == "" || strings.ContainsFunc(text, unicode.IsSpace)
}

func (editor *Editor) userError() bool {
	return strings.ContainsFunc(strings.TrimSpace(editor.user.Text()), unicode.IsSpace)
}

func (editor *Editor) keyError(saved []vault.Key) bool {
	if editor.keepsAgent() || editor.auth.Value != authKey {
		return false
	}

	return !slices.ContainsFunc(saved, func(stored vault.Key) bool { return stored.ID == editor.keyID })
}

func (editor *Editor) submit() {
	editor.tried = true
	addr := strings.TrimSpace(editor.address.Text())

	if editor.addressError() || editor.portError() || editor.userError() || editor.keyError(editor.app.Data().Keys) {
		return
	}

	host := editor.host
	host.Label = strings.TrimSpace(editor.label.Text())
	host.Address = addr
	host.Username = strings.TrimSpace(editor.user.Text())
	host.Group = strings.TrimSpace(editor.folder.Text())
	host.StartupCommand = strings.TrimSpace(editor.startup.Text())
	host.Port = 22

	if text := strings.TrimSpace(editor.port.Text()); text != "" {
		host.Port, _ = strconv.Atoi(text)
	}

	host.Auth, host.KeyID, host.Password = authFor(editor.keepsAgent(), editor.auth.Value, editor.keyID, editor.password.Text())

	if _, err := editor.app.Vault().SaveHost(host); err != nil {
		editor.app.Notify("Couldn't save the host", ui.Sentence(err))
		return
	}

	editor.app.Pop()
}

func Icon(settings config.Settings, host vault.Host) (*icons.Icon, color.NRGBA) {
	if settings.HostIcons == config.HostIconsTerminal {
		return icons.Terminal, color.NRGBA{}
	}

	brand, ok := icons.OS(host.OS)

	if !ok {
		return icons.Terminal, color.NRGBA{}
	}

	if settings.HostIconTint == config.HostIconTintMono {
		return brand.Icon, color.NRGBA{}
	}

	return brand.Icon, brand.Color
}
