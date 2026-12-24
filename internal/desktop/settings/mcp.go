package settings

import (
	"encoding/json"
	"image"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	windgatemcp "github.com/northlighthq/windgate/internal/mcp"
)

const (
	mcpRevealKey    = 7
	mcpRevealHidden = 0.001
	mcpRevealRise   = unit.Dp(12)
	recentActivity  = 6
	activityRefresh = 2 * time.Second
	hostsAll        = 0
	hostsFolders    = 1
	clientConfigKey = "windgate"
	appImageEnv     = "APPIMAGE"
	fallbackCommand = "windgate"
	mimeText        = "application/text"
	timeLayout      = "Jan 2 15:04"
	confirmWidth    = 460
)

const (
	askEnable = iota + 1
	askExecute
	askWriteFiles
)

const mcpWarning = "Any AI client or program that can run Windgate as your user will be able to start its MCP server and use what you allow next: read your hosts, keys and snippets, change which keys can sign in to your servers, run commands, work with files and start tunnels on them.\n\nOnly turn it on if you trust the clients you connect. Passwords and private keys are never shared, and you can turn it off at any time."

const execWarning = "MCP clients will be able to run any command on the hosts below as the user Windgate signs in with, including commands that change or delete things.\n\nEach command is logged, stopped after its time limit and never gets a terminal. Only allow it for clients you trust, and share as few hosts as you can."

const writeWarning = "MCP clients will be able to create and replace files on the hosts below as the user Windgate signs in with. Changing files like ~/.bashrc, crontabs or service settings can make a server run commands, so this is as powerful as allowing commands.\n\nWindgate never writes in ~/.ssh or authorized_keys, only replaces a file when asked to and logs every path. Only allow it for clients you trust."

type mcpSettings struct {
	enabled, read, write widget.Bool
	exec, files, writes  widget.Bool
	tunnels              widget.Bool
	saving               async
	queued               *vault.MCPPolicy
	ask                  int
	scope                kit.Segmented
	folders              map[string]*widget.Bool
	copy                 widget.Clickable
	activity             []windgatemcp.Record
	loaded               time.Time
	message              string
	confirming           bool
	confirmDlg           kit.Dialog
	confirmOK, cancel    widget.Clickable
	folderList           []string
	folderRev            uint64
	folderOK             bool
}

func (s *mcpSettings) allFolders(v *vault.Vault) []string {
	if rev := v.Revision(); !s.folderOK || rev != s.folderRev {
		s.folderList, s.folderRev, s.folderOK = v.Snapshot().AllFolders(), rev, true
	}

	return s.folderList
}

func (s *mcpSettings) folder(name string) *widget.Bool {
	if s.folders == nil {
		s.folders = map[string]*widget.Bool{}
	}

	b := s.folders[name]

	if b == nil {
		b = new(widget.Bool)
		s.folders[name] = b
	}

	return b
}

func (s *mcpSettings) sync(p vault.MCPPolicy, folders []string) {
	s.enabled.Value, s.read.Value, s.write.Value, s.exec.Value = p.Enabled, p.Read, p.Access, p.Execute
	s.files.Value, s.writes.Value, s.tunnels.Value = p.Files, p.Files && p.WriteFiles, p.Tunnels
	s.scope.Value = hostsFolders

	if p.AllHosts {
		s.scope.Value = hostsAll
	}

	for _, f := range append([]string{vault.RootFolder}, folders...) {
		s.folder(f).Value = slices.Contains(p.Folders, f)
	}
}

func (s *mcpSettings) policy(folders []string) vault.MCPPolicy {
	p := vault.MCPPolicy{Enabled: s.enabled.Value, Read: s.read.Value, Access: s.write.Value, Execute: s.exec.Value, Files: s.files.Value, WriteFiles: s.files.Value && s.writes.Value, Tunnels: s.tunnels.Value, AllHosts: s.scope.Value == hostsAll}

	for _, f := range append([]string{vault.RootFolder}, folders...) {
		if s.folder(f).Value {
			p.Folders = append(p.Folders, f)
		}
	}

	return p
}

func (s *mcpSettings) save(a base.Host, p vault.MCPPolicy) {
	if s.saving.busy() {
		s.queued = &p
		return
	}

	s.message = ""
	v := a.Vault()
	s.saving.run(a, func() error { return v.SetMCP(p) })
}

func (s *mcpSettings) settle(a base.Host) {
	err, ok := s.saving.poll()

	if !ok {
		return
	}

	if err != nil {
		s.message, s.queued = err.Error(), nil
		return
	}

	if q := s.queued; q != nil {
		s.queued = nil
		s.save(a, *q)
	}
}

func (s *mcpSettings) update(a base.Host, gtx C) {
	s.settle(a)
	v := a.Vault()
	current := v.MCP()
	folders := s.allFolders(v)
	changed := false

	for _, b := range []*widget.Bool{&s.enabled, &s.read, &s.write, &s.exec, &s.files, &s.writes, &s.tunnels} {
		if b.Update(gtx) {
			changed = true
		}
	}

	if s.scope.Update(gtx) {
		changed = true
	}

	for _, f := range append([]string{vault.RootFolder}, folders...) {
		if s.folder(f).Update(gtx) {
			changed = true
		}
	}

	switch {
	case changed && s.enabled.Value && !current.Enabled:
		s.confirming, s.ask = true, askEnable
	case changed && s.exec.Value && !current.Execute:
		s.confirming, s.ask = true, askExecute
	case changed && s.files.Value && s.writes.Value && !(current.Files && current.WriteFiles):
		s.confirming, s.ask = true, askWriteFiles
	case changed:
		s.save(a, s.policy(folders))
	}

	if !s.saving.busy() {
		s.sync(v.MCP(), folders)
	}

	if s.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: mimeText, Data: io.NopCloser(strings.NewReader(clientConfig()))})
		a.Toasts().Success("Copied", "Paste it into your MCP client's settings.")
	}

	if gtx.Now.Sub(s.loaded) > activityRefresh {
		s.activity, s.loaded = windgatemcp.Recent(recentActivity), gtx.Now
	}
}

func (s *mcpSettings) confirm(a base.Host, gtx C) {
	k := a.Kit()

	title, body, action := "Turn on MCP?", mcpWarning, "Turn on MCP"

	switch s.ask {
	case askExecute:
		title, body, action = "Let MCP clients run commands?", execWarning, "Allow commands"
	case askWriteFiles:
		title, body, action = "Let MCP clients write files?", writeWarning, "Allow writing"
	}

	if s.confirmOK.Clicked(gtx) {
		p := a.Vault().MCP()

		switch s.ask {
		case askExecute:
			p.Execute = true
		case askWriteFiles:
			p.Files, p.WriteFiles = true, true
		default:
			p.Enabled = true
		}

		s.save(a, p)
		s.confirming = false
		return
	}

	if s.cancel.Clicked(gtx) {
		s.confirming = false
		return
	}

	closed := k.Dialog(gtx, &s.confirmDlg, kit.DialogOpts{
		Title: title,
		Width: confirmWidth,
		Body: func(gtx C) D {
			return layout.Flex{Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Right: 12, Top: 2}.Layout(gtx, func(gtx C) D { return icons.Shield.Layout(gtx, 20, k.Th.Warning) })
				}),
				layout.Flexed(1, func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Color: k.Th.TextMuted, MaxLines: 12}, body)
				}),
			)
		},
		Footer: kit.Buttons(
			func(gtx C) D { return k.Button(gtx, &s.cancel, kit.Ghost, nil, "Cancel") },
			func(gtx C) D { return k.Button(gtx, &s.confirmOK, kit.Danger, nil, action) },
		),
	})

	if closed {
		s.confirming = false
	}
}

var clientConfig = sync.OnceValue(func() string {
	exe, err := os.Executable()

	if err != nil {
		exe = fallbackCommand
	}

	if appImage := os.Getenv(appImageEnv); appImage != "" {
		exe = appImage
	}

	cfg := map[string]any{"mcpServers": map[string]any{clientConfigKey: map[string]any{"command": exe, "args": []string{windgatemcp.Command}}}}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return string(b)
})

func (d *Dialog) mcpPage(a base.Host, p page) []layout.FlexChild {
	k := p.k
	th := k.Th
	s := &d.mcp
	v := a.Vault()

	main := []layout.Widget{
		p.item("Allow MCP", "Lets an MCP client start Windgate's server with “windgate mcp”. Off by default, and an imported file can never turn it on.", p.toggle(&s.enabled)),
	}

	if s.message != "" {
		main = append(main, p.note(s.message, th.Danger))
	}

	if s.enabled.Value && v.HasPassword() && !v.OSUnlock() {
		main = append(main, p.note("Your vault only opens with the master password, which an MCP client can't type. Turn on unlocking with "+vault.OSName+" in Security for MCP to work.", th.Warning))
	}

	children := []layout.FlexChild{
		p.header(settingsPages[pageMCP].title),
		p.group("Model Context Protocol", main...),
	}

	hosts := []layout.Widget{
		p.item("Reach", "Every host, or only the folders you pick.", p.segmented(&s.scope, []string{"All hosts", "Chosen folders"})),
	}

	if s.scope.Value == hostsFolders {
		folders := append([]string{vault.RootFolder}, s.allFolders(v)...)

		hosts = append(hosts, p.block(func(gtx C) D {
			rows := make([]layout.FlexChild, 0, len(folders)+1)

			for i, f := range folders {
				label := strings.ReplaceAll(f, vault.FolderSep, " › ")

				if f == vault.RootFolder {
					label = "Hosts without a folder"
				}

				rows = append(rows, layout.Rigid(func(gtx C) D {
					in := layout.Inset{}

					if i > 0 {
						in.Top = 10
					}

					return in.Layout(gtx, func(gtx C) D { return k.Checkbox(gtx, s.folder(f), label) })
				}))
			}

			if !v.MCP().Scoped() {
				rows = append(rows, layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 12}.Layout(gtx, func(gtx C) D {
						return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Warning, MaxLines: 2}, "No folders chosen yet, so MCP clients can't reach any host.")
					})
				}))
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}))
	}

	activity := []layout.Widget{}

	if len(s.activity) == 0 {
		activity = append(activity, p.note("Nothing yet.", th.TextMuted))
	}

	for i := len(s.activity) - 1; i >= 0; i-- {
		r := s.activity[i]
		title := r.Tool

		if r.Host != "" {
			title += " · " + r.Host
		}

		desc, c := r.Time.Local().Format(timeLayout), th.TextMuted

		if r.Command != "" {
			desc += " · " + r.Command
		}

		if r.Path != "" {
			desc += " · " + r.Path
		}

		if r.Tunnel != "" {
			desc += " · " + r.Tunnel
		}

		if r.Outcome != windgatemcp.OutcomeOK {
			desc, c = desc+" · "+r.Error, th.Danger
		}

		activity = append(activity, p.itemColor(title, desc, c, nil))
	}

	perms := []layout.Widget{
		p.item("Read", "List hosts, keys and snippets, and see which keys each host accepts.", p.toggle(&s.read)),
		p.item("Change access", "Add and remove keys in a host's authorized_keys. Windgate backs the file up first and never removes the key it signs in with.", p.toggle(&s.write)),
		p.itemColor("Run commands", "Run any command or snippet on the hosts below, without a terminal and with a time limit. Every command is logged.", th.Warning, p.toggle(&s.exec)),
		p.item("Read files", "Browse folders and read files on the hosts below over SFTP.", p.toggle(&s.files)),
	}

	if s.files.Value {
		perms = append(perms, p.itemColor("Write files", "Create and replace files, never in ~/.ssh. A file is only replaced when the client asks to, and every path is logged.", th.Warning, p.toggle(&s.writes)))
	}

	perms = append(perms, p.item("Start tunnels", "Start and stop the tunnels saved for the hosts below, only those that listen on this computer. They stop after their time limit, when the client disconnects or when you turn this off.", p.toggle(&s.tunnels)))

	return append(children, layout.Rigid(func(gtx C) D {
		return mcpReveal(k, gtx, &s.enabled,
			p.group("Permissions", perms...),
			p.group("Hosts", hosts...),
			p.group("Connect a client",
				p.note("Add this to your MCP client's configuration:", th.TextMuted),
				p.block(func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Mono: true, MaxLines: 12}, clientConfig())
				}),
				p.block(func(gtx C) D { return k.Button(gtx, &s.copy, kit.Secondary, icons.Copy, "Copy configuration") }),
			),
			p.group("Recent activity", activity...),
		)
	}))
}

func mcpReveal(k *kit.Kit, gtx C, enabled *widget.Bool, groups ...layout.FlexChild) D {
	shown := k.Animated(gtx, kit.Key(enabled, mcpRevealKey), kit.B2F(enabled.Value), kit.Slow)

	if shown <= mcpRevealHidden {
		return D{}
	}

	macro := op.Record(gtx.Ops)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, groups...)
	call := macro.Stop()

	if shown >= 1 {
		call.Add(gtx.Ops)
		return dims
	}

	height := int(float32(dims.Size.Y) * shown)
	rise := int(float32(gtx.Dp(mcpRevealRise)) * (1 - shown))
	defer clip.Rect{Max: image.Pt(dims.Size.X, height)}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	defer op.Offset(image.Pt(0, rise)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return D{Size: image.Pt(dims.Size.X, height)}
}
