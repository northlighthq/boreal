package keys

import (
	"image/color"
	"io"
	"strconv"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const mimeText = "application/text"

type List struct {
	app   ui.Host
	list  widget.List
	rows  map[string]*widget.Clickable
	add   widget.Clickable
	empty widget.Clickable
	count int
}

func NewList(app ui.Host) *List {
	return &List{app: app, rows: map[string]*widget.Clickable{}}
}

func (list *List) Title() string { return "Keys" }

func (list *List) Subtitle() string {
	switch list.count {
	case 0:
		return ""
	case 1:
		return "1 key"
	}

	return strconv.Itoa(list.count) + " keys"
}

func (list *List) Actions() []ui.Action {
	if list.count == 0 {
		return nil
	}

	return []ui.Action{{Name: "Add key", Icon: icons.Add, Click: &list.add, Do: func() { list.app.ShowSheet(addSheet(list.app)) }}}
}

func (list *List) Layout(gtx Context) Dimensions {
	toolkit := list.app.Kit()
	all := list.app.Data().Keys
	list.count = len(all)

	if list.add.Clicked(gtx) || list.empty.Clicked(gtx) {
		list.app.ShowSheet(addSheet(list.app))
	}

	for _, kk := range all {
		if button := list.rows[kk.ID]; button != nil && button.Clicked(gtx) {
			list.app.Push(NewDetail(list.app, kk.ID))
		}
	}

	if len(all) == 0 {
		return ui.Empty(gtx, toolkit, icons.LucideKey, "No SSH keys",
			"Sign in without typing a password. Generate a key here and add its public half to the server, or import one you already use.",
			func(gtx Context) Dimensions {
				return ui.Button(gtx, toolkit, &list.empty, ui.Primary, icons.Add, "Add key", true)
			})
	}

	rows := make([]ui.Widget, len(all))

	for index, kk := range all {
		clk := list.rows[kk.ID]

		if clk == nil {
			clk = new(widget.Clickable)
			list.rows[kk.ID] = clk
		}

		rows[index] = func(gtx Context) Dimensions {
			return ui.Row(gtx, toolkit, clk, ui.RowOpts{
				Lead:     ui.TileFor(toolkit, icons.LucideKey, color.NRGBA{}),
				Title:    kk.Label,
				Subtitle: describe(kk),
				Chevron:  true,
			})
		}
	}

	return ui.Page(gtx, &list.list, func(gtx Context) Dimensions { return ui.Section(gtx, toolkit, "", rows...) })
}

func addSheet(app ui.Host) *ui.Sheet {
	return &ui.Sheet{
		Title: "Add a key",
		Items: []ui.SheetItem{
			{Icon: icons.LucideKey, Label: "Generate a new key", Do: func() { app.Push(NewGenerate(app)) }},
			{Icon: icons.Paste, Label: "Import a private key", Do: func() { app.Push(NewImport(app)) }},
		},
	}
}

func describe(stored vault.Key) string {
	keyType := KeyType(stored)

	if fp := sshx.Fingerprint(stored.Public); fp != "" {
		keyType += " · " + short(fp)
	}

	return keyType
}

func KeyType(stored vault.Key) string {
	return strings.ToUpper(strings.TrimPrefix(stored.Type, "ssh-"))
}

func short(fp string) string {
	if len(fp) > 22 {
		return fp[:22] + "…"
	}

	return fp
}

type Generate struct {
	app  ui.Host
	name widget.Editor
	pass widget.Editor
	make widget.Clickable
	list widget.List
}

func NewGenerate(app ui.Host) *Generate {
	generate := &Generate{app: app}
	ui.SetupField(&generate.name, key.HintAny, false)
	ui.SetupField(&generate.pass, key.HintPassword, true)
	generate.name.SetText("Phone key")
	return generate
}

func (generate *Generate) Title() string { return "New key" }

func (generate *Generate) Actions() []ui.Action {
	return []ui.Action{{Name: "Generate", Icon: icons.Check, Click: &generate.make, Do: generate.generate, Primary: true}}
}

func (generate *Generate) generate() {
	name := strings.TrimSpace(generate.name.Text())

	if name == "" {
		name = "Phone key"
	}

	kk, err := sshx.GenerateKey(sshx.KeyEd25519, 0, name, generate.pass.Text())

	if err == nil {
		kk, err = generate.app.Vault().SaveKey(kk)
	}

	if err != nil {
		generate.app.Notify("Couldn't create the key", ui.Sentence(err))
		return
	}

	generate.app.Pop()
	generate.app.Push(NewDetail(generate.app, kk.ID))
}

func (generate *Generate) Layout(gtx Context) Dimensions {
	toolkit := generate.app.Kit()

	return ui.Page(gtx, &generate.list,
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.FormRow(gtx, toolkit, "Name", &generate.name, ui.FormOpts{Hint: "Phone key"})
				},
				func(gtx Context) Dimensions {
					return ui.FormRow(gtx, toolkit, "Passphrase", &generate.pass, ui.FormOpts{Hint: "Optional"})
				},
			)
		},
		func(gtx Context) Dimensions {
			return ui.Caption(gtx, toolkit, "Windgate creates an Ed25519 key, the modern default for SSH. A passphrase encrypts the key itself, so it stays protected if you export it. Windgate keeps it in your vault and uses it for you. Add the public key to ~/.ssh/authorized_keys on your servers.")
		},
	)
}

type Import struct {
	app   ui.Host
	name  widget.Editor
	data  widget.Editor
	pass  widget.Editor
	paste widget.Clickable
	save  widget.Clickable
	list  widget.List
	err   string
}

func NewImport(app ui.Host) *Import {
	im := &Import{app: app}
	ui.SetupField(&im.name, key.HintAny, false)
	ui.SetupField(&im.pass, key.HintPassword, true)
	im.data.InputHint = key.HintPassword
	return im
}

func (im *Import) Title() string { return "Import key" }

func (im *Import) Actions() []ui.Action {
	return []ui.Action{{Name: "Import", Icon: icons.Check, Click: &im.save, Do: im.submit, Primary: true}}
}

func (im *Import) Layout(gtx Context) Dimensions {
	toolkit := im.app.Kit()

	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: im, Type: mimeText})

		if !ok {
			break
		}

		if dataEvent, ok := ev.(transfer.DataEvent); ok {
			if reader := dataEvent.Open(); reader != nil {
				data, _ := io.ReadAll(io.LimitReader(reader, 64<<10))
				reader.Close()
				im.data.SetText(strings.TrimSpace(string(data)))
			}
		}
	}

	if im.paste.Clicked(gtx) {
		gtx.Execute(clipboard.ReadCmd{Tag: im})
	}

	event.Op(gtx.Ops, im)
	return ui.Page(gtx, &im.list,
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.FormRow(gtx, toolkit, "Name", &im.name, ui.FormOpts{Hint: "Work laptop key"})
				},
			)
		},
		func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Section(gtx, toolkit, "Private key",
						func(gtx Context) Dimensions {
							return ui.FormArea(gtx, toolkit, &im.data, ui.FormOpts{Hint: "-----BEGIN OPENSSH PRIVATE KEY-----", Mono: true})
						},
						func(gtx Context) Dimensions {
							return ui.ActionRow(gtx, toolkit, &im.paste, icons.Paste, "Paste from clipboard", ui.Primary)
						},
					)
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					if im.err == "" {
						return Dimensions{}
					}

					return layout.Inset{Left: 4, Top: 8}.Layout(gtx, func(gtx Context) Dimensions {
						return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextCaption, Color: toolkit.Th.Danger, MaxLines: 3}, im.err)
					})
				}),
			)
		},
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.FormRow(gtx, toolkit, "Passphrase", &im.pass, ui.FormOpts{Hint: "If the key has one"})
				},
			)
		},
	)
}

func (im *Import) submit() {
	name := strings.TrimSpace(im.name.Text())

	if name == "" {
		name = "Imported key"
	}

	kk, err := sshx.ImportKey(name, []byte(strings.TrimSpace(im.data.Text())), im.pass.Text())

	if err != nil {
		im.err = "This doesn't look like a private key, or the passphrase is wrong."
		return
	}

	kk, err = im.app.Vault().SaveKey(kk)

	if err != nil {
		im.app.Notify("Couldn't save the key", ui.Sentence(err))
		return
	}

	im.app.Pop()
	im.app.Push(NewDetail(im.app, kk.ID))
}

type Detail struct {
	app    ui.Host
	id     string
	copy   widget.Clickable
	remove widget.Clickable
	list   widget.List
}

func NewDetail(app ui.Host, id string) *Detail {
	return &Detail{app: app, id: id}
}

func (detail *Detail) Title() string {
	if kk, ok := detail.app.Vault().Key(detail.id); ok {
		return kk.Label
	}

	return "Key"
}

func (detail *Detail) Layout(gtx Context) Dimensions {
	toolkit := detail.app.Kit()
	th := toolkit.Th
	kk, ok := detail.app.Vault().Key(detail.id)

	if !ok {
		return Dimensions{Size: gtx.Constraints.Max}
	}

	if detail.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: mimeText, Data: io.NopCloser(strings.NewReader(kk.Public))})
		detail.app.Notify("Public key copied", "Paste it into ~/.ssh/authorized_keys on the server.")
	}

	if detail.remove.Clicked(gtx) {
		detail.confirmDelete(kk)
	}

	return ui.Page(gtx, &detail.list,
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, nil, ui.RowOpts{Title: "Type", Value: KeyType(kk)})
				},
				func(gtx Context) Dimensions {
					return ui.Row(gtx, toolkit, nil, ui.RowOpts{Title: "Fingerprint", Subtitle: sshx.Fingerprint(kk.Public), Mono: true})
				},
				func(gtx Context) Dimensions {
					value := "No"

					if kk.Passphrase != "" || strings.Contains(kk.Private, "ENCRYPTED") {
						value = "Yes"
					}

					return ui.Row(gtx, toolkit, nil, ui.RowOpts{Title: "Passphrase", Value: value})
				},
			)
		},
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "Public key",
				func(gtx Context) Dimensions {
					return layout.Inset{Left: ui.Gutter, Right: ui.Gutter, Top: 14, Bottom: 14}.Layout(gtx, func(gtx Context) Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextCaption, Color: th.TextMuted, Mono: true, MaxLines: 12}, kk.Public)
					})
				},
				func(gtx Context) Dimensions {
					return ui.ActionRow(gtx, toolkit, &detail.copy, icons.Copy, "Copy public key", ui.Primary)
				},
			)
		},
		func(gtx Context) Dimensions {
			return ui.Section(gtx, toolkit, "",
				func(gtx Context) Dimensions {
					return ui.ActionRow(gtx, toolkit, &detail.remove, icons.Delete, "Delete key", ui.Destructive)
				},
			)
		},
	)
}

func (detail *Detail) confirmDelete(kk vault.Key) {
	used := 0

	for _, host := range detail.app.Data().Hosts {
		if host.KeyID == kk.ID {
			used++
		}
	}

	msg := "The private key is erased from this device. Servers that only accept this key will refuse the connection."

	if used > 0 {
		msg = hostsUsing(used) + " this key and will ask for a password instead. " + msg
	}

	detail.app.Ask(&ui.Dialog{
		Title:   "Delete " + kk.Label + "?",
		Message: msg,
		Confirm: "Delete key",
		Cancel:  "Cancel",
		Danger:  true,
		Reply: func(ok bool, _ string) {
			if !ok {
				return
			}

			if err := detail.app.Vault().DeleteKey(kk.ID); err != nil {
				detail.app.Notify("Couldn't delete the key", ui.Sentence(err))
				return
			}

			detail.app.Pop()
		},
	})
}

func hostsUsing(count int) string {
	if count == 1 {
		return "1 host uses"
	}

	return strconv.Itoa(count) + " hosts use"
}
