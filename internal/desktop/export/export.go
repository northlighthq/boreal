package export

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/backup"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)

type Dialog struct {
	app base.Host
	dlg kit.Dialog

	hosts, keys, secrets, forwards, snippets, known widget.Bool

	password, confirm widget.Editor
	generate, reveal  widget.Clickable
	ok, cancel        widget.Clickable
	shown             bool
	focused           bool
	err               string
	list              layout.List
}

func New(app base.Host) *Dialog {
	dialog := &Dialog{app: app}
	dialog.hosts.Value, dialog.keys.Value, dialog.forwards.Value, dialog.snippets.Value, dialog.known.Value = true, true, true, true, true

	for _, editor := range []*widget.Editor{&dialog.password, &dialog.confirm} {
		editor.SingleLine, editor.Submit, editor.Mask = true, true, '•'
	}

	dialog.list.Axis = layout.Vertical
	return dialog
}

func (dialog *Dialog) Dialog() *kit.Dialog {
	return &dialog.dlg
}

func (dialog *Dialog) selection() backup.Selection {
	return backup.Selection{
		Hosts:      dialog.hosts.Value,
		Keys:       dialog.keys.Value,
		Secrets:    dialog.secrets.Value,
		Forwards:   dialog.forwards.Value && dialog.hosts.Value,
		Snippets:   dialog.snippets.Value,
		KnownHosts: dialog.known.Value,
	}
}

func (dialog *Dialog) submit() bool {
	pass := dialog.password.Text()
	selection := dialog.selection()

	switch {
	case !selection.Hosts && !selection.Keys && !selection.Snippets && !selection.KnownHosts:
		dialog.err = "Choose something to export."
	case len([]rune(pass)) < backup.MinPassword:
		dialog.err = fmt.Sprintf("The password must be at least %d characters long.", backup.MinPassword)
	case pass != dialog.confirm.Text():
		dialog.err = "The passwords don't match."
	default:
		go write(dialog.app, dialog.app.Vault().Snapshot(), selection, pass)
		return true
	}

	return false
}

func write(app base.Host, data vault.Data, selection backup.Selection, pass string) {
	raw, err := backup.Export(data, selection, pass)

	if err != nil {
		app.Toasts().Error("Couldn't export", err.Error())
		return
	}

	writer, err := app.Explorer().CreateFile("windgate-export" + backup.Extension)

	if err != nil {
		return
	}

	defer writer.Close()

	if _, err := writer.Write(raw); err != nil {
		app.Toasts().Error("Couldn't save the export", err.Error())
		return
	}

	app.Toasts().Success("Data exported", "Keep the file and its password in separate places.")
}

func (dialog *Dialog) Layout(gtx Context) bool {
	ui := dialog.app.Kit()
	th := ui.Th

	if dialog.cancel.Clicked(gtx) {
		return true
	}

	submit := dialog.ok.Clicked(gtx)

	for _, editor := range []*widget.Editor{&dialog.password, &dialog.confirm} {
		for {
			ev, ok := editor.Update(gtx)

			if !ok {
				break
			}

			if _, ok := ev.(widget.SubmitEvent); ok {
				submit = true
			}
		}
	}

	if submit && dialog.submit() {
		return true
	}

	if dialog.generate.Clicked(gtx) {
		password := backup.GeneratePassword()
		dialog.password.SetText(password)
		dialog.confirm.SetText(password)
		dialog.shown, dialog.err = true, ""
	}

	if dialog.reveal.Clicked(gtx) {
		dialog.shown = !dialog.shown
	}

	mask := '•'

	if dialog.shown {
		mask = 0
	}

	dialog.password.Mask, dialog.confirm.Mask = mask, mask

	if !dialog.focused {
		gtx.Execute(key.FocusCmd{Tag: &dialog.password})
		dialog.focused = true
	}

	check := func(toggle *widget.Bool, label string) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions { return ui.Checkbox(gtx, toggle, label) })
		})
	}

	muted := func(text string) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 4}, text)
		})
	}

	field := func(ed *widget.Editor, hint string) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
				ic := icons.Visibility

				if dialog.shown {
					ic = icons.VisibilityOff
				}

				return ui.Field(gtx, ed, kit.FieldOpts{Icon: icons.Lock, Hint: hint, Mono: dialog.shown, Invalid: dialog.err != "", Trailing: func(gtx Context) Dimensions {
					if ed != &dialog.password {
						return Dimensions{}
					}

					return ui.IconButtonSized(gtx, &dialog.reveal, ic, false, 22, 16, th.TextMuted)
				}})
			})
		})
	}

	children := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions { return ui.SectionTitle(gtx, "WHAT TO EXPORT") }),
		layout.Rigid(kit.Gap(10)),
		check(&dialog.hosts, "Hosts and folders"),
		check(&dialog.forwards, "Port forwarding rules"),
		check(&dialog.keys, "SSH keys (private keys included)"),
		check(&dialog.snippets, "Snippets"),
		check(&dialog.known, "Known hosts"),
		check(&dialog.secrets, "Host passwords and saved key passphrases"),
		layout.Rigid(kit.Gap(10)),
		layout.Rigid(func(gtx Context) Dimensions { return ui.SectionTitle(gtx, "PASSWORD") }),
		layout.Rigid(kit.Gap(10)),
		field(&dialog.password, "Password for the file"),
		field(&dialog.confirm, "Repeat it"),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Button(gtx, &dialog.generate, kit.Secondary, icons.Key, "Generate a strong password")
			})
		}),
	}

	if dialog.err != "" {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Danger}, dialog.err)
			})
		}))
	}

	children = append(children, muted("Anyone with the file and its password can read what's inside, so keep them apart. Windgate can't recover a lost password."))

	return ui.Dialog(gtx, &dialog.dlg, kit.DialogOpts{
		Title:    "Export data",
		Subtitle: "Creates an encrypted .windgate file you can import on another computer.",
		Width:    520,
		Body: func(gtx Context) Dimensions {
			return dialog.list.Layout(gtx, 1, func(gtx Context, _ int) Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		},
		Footer: kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &dialog.cancel, kit.Ghost, nil, "Cancel") },
			func(gtx Context) Dimensions {
				return ui.Button(gtx, &dialog.ok, kit.Primary, icons.Download, "Export…")
			},
		),
	})
}

func Import(app base.Host) {
	reader, err := app.Explorer().ChooseFile(append([]string{backup.Extension}, backup.LegacyExtensions...)...)

	if err != nil {
		return
	}

	raw, err := io.ReadAll(reader)
	reader.Close()

	if err != nil {
		app.Toasts().Error("Couldn't read the file", err.Error())
		return
	}

	msg := "Enter the password this export was protected with."

	for {
		pass, ok := app.AskPassword("Import data", msg)

		if !ok {
			return
		}

		data, err := backup.Import(raw, pass)

		if errors.Is(err, backup.ErrWrongPassword) {
			msg = "That password doesn't open this file. Try again."
			continue
		}

		if err != nil {
			app.Toasts().Error("Couldn't import", err.Error())
			return
		}

		defanged := backup.Defang(&data)
		kept, unknown := backup.NewKnownHosts(app.Vault().Snapshot().KnownHosts, data.KnownHosts)
		data.KnownHosts = kept
		st, err := app.Vault().Merge(data)

		if err != nil {
			app.Toasts().Error("Couldn't import", err.Error())
			return
		}

		if len(unknown) > 0 && app.AskTrustHosts(unknown) {
			trusted, err := app.Vault().Merge(vault.Data{KnownHosts: unknown})

			if err != nil {
				app.Toasts().Error("Couldn't trust the servers", err.Error())
				return
			}

			st.KnownHosts += trusted.KnownHosts
		}

		app.Toasts().Success("Data imported", summary(st))

		if len(defanged) > 0 {
			app.Toasts().Info("Commands and tunnels left off", fmt.Sprintf("Proxy commands, commands run on connect, agent forwarding, SSH agents on other computers and tunnels that start on their own aren't imported, so a shared file can't run anything, reach out from this computer or lend your keys to a server. Review: %s.", strings.Join(defanged, ", ")))
		}

		if st.Conflicts > 0 {
			app.Toasts().Info("Some host keys were kept", fmt.Sprintf("%d known hosts had a different key in the file; the ones you already trusted were kept.", st.Conflicts))
		}

		return
	}
}

func summary(st vault.MergeStats) string {
	var parts []string

	add := func(count int, one, many string) {
		switch {
		case count == 1:
			parts = append(parts, "1 "+one)
		case count > 1:
			parts = append(parts, fmt.Sprintf("%d %s", count, many))
		}
	}

	add(st.Hosts, "host", "hosts")
	add(st.Keys, "key", "keys")
	add(st.Forwards, "rule", "rules")
	add(st.Snippets, "snippet", "snippets")
	add(st.KnownHosts, "known host", "known hosts")

	if len(parts) == 0 {
		return "Nothing new in the file."
	}

	return strings.Join(parts, ", ")
}

func SSHConfig(app base.Host) {
	hosts := app.Vault().Snapshot().Hosts

	if len(hosts) == 0 {
		app.Toasts().Info("No hosts to export", "")
		return
	}

	writer, err := app.Explorer().CreateFile("config")

	if err != nil {
		return
	}

	defer writer.Close()

	if _, err := writer.Write(backup.SSHConfig(hosts)); err != nil {
		app.Toasts().Error("Couldn't save the file", err.Error())
		return
	}

	app.Toasts().Success("SSH config exported", fmt.Sprintf("%d hosts, without passwords or keys.", len(hosts)))
}
