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

func (section *mcpSettings) allFolders(store *vault.Vault) []string {
	if rev := store.Revision(); !section.folderOK || rev != section.folderRev {
		section.folderList, section.folderRev, section.folderOK = store.Snapshot().AllFolders(), rev, true
	}

	return section.folderList
}

func (section *mcpSettings) folder(name string) *widget.Bool {
	if section.folders == nil {
		section.folders = map[string]*widget.Bool{}
	}

	toggle := section.folders[name]

	if toggle == nil {
		toggle = new(widget.Bool)
		section.folders[name] = toggle
	}

	return toggle
}

func (section *mcpSettings) sync(policy vault.MCPPolicy, folders []string) {
	section.enabled.Value, section.read.Value, section.write.Value, section.exec.Value = policy.Enabled, policy.Read, policy.Access, policy.Execute
	section.files.Value, section.writes.Value, section.tunnels.Value = policy.Files, policy.Files && policy.WriteFiles, policy.Tunnels
	section.scope.Value = hostsFolders

	if policy.AllHosts {
		section.scope.Value = hostsAll
	}

	for _, file := range append([]string{vault.RootFolder}, folders...) {
		section.folder(file).Value = slices.Contains(policy.Folders, file)
	}
}

func (section *mcpSettings) policy(folders []string) vault.MCPPolicy {
	policy := vault.MCPPolicy{Enabled: section.enabled.Value, Read: section.read.Value, Access: section.write.Value, Execute: section.exec.Value, Files: section.files.Value, WriteFiles: section.files.Value && section.writes.Value, Tunnels: section.tunnels.Value, AllHosts: section.scope.Value == hostsAll}

	for _, file := range append([]string{vault.RootFolder}, folders...) {
		if section.folder(file).Value {
			policy.Folders = append(policy.Folders, file)
		}
	}

	return policy
}

func (section *mcpSettings) save(app base.Host, policy vault.MCPPolicy) {
	if section.saving.busy() {
		section.queued = &policy
		return
	}

	section.message = ""
	store := app.Vault()
	section.saving.run(app, func() error { return store.SetMCP(policy) })
}

func (section *mcpSettings) settle(app base.Host) {
	err, ok := section.saving.poll()

	if !ok {
		return
	}

	if err != nil {
		section.message, section.queued = err.Error(), nil
		return
	}

	if policy := section.queued; policy != nil {
		section.queued = nil
		section.save(app, *policy)
	}
}

func (section *mcpSettings) update(app base.Host, gtx Context) {
	section.settle(app)
	store := app.Vault()
	current := store.MCP()
	folders := section.allFolders(store)
	changed := false

	for _, toggle := range []*widget.Bool{&section.enabled, &section.read, &section.write, &section.exec, &section.files, &section.writes, &section.tunnels} {
		if toggle.Update(gtx) {
			changed = true
		}
	}

	if section.scope.Update(gtx) {
		changed = true
	}

	for _, file := range append([]string{vault.RootFolder}, folders...) {
		if section.folder(file).Update(gtx) {
			changed = true
		}
	}

	switch {
	case changed && section.enabled.Value && !current.Enabled:
		section.confirming, section.ask = true, askEnable
	case changed && section.exec.Value && !current.Execute:
		section.confirming, section.ask = true, askExecute
	case changed && section.files.Value && section.writes.Value && !(current.Files && current.WriteFiles):
		section.confirming, section.ask = true, askWriteFiles
	case changed:
		section.save(app, section.policy(folders))
	}

	if !section.saving.busy() {
		section.sync(store.MCP(), folders)
	}

	if section.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: mimeText, Data: io.NopCloser(strings.NewReader(clientConfig()))})
		app.Toasts().Success("Copied", "Paste it into your MCP client's settings.")
	}

	if gtx.Now.Sub(section.loaded) > activityRefresh {
		section.activity, section.loaded = windgatemcp.Recent(recentActivity), gtx.Now
	}
}

func (section *mcpSettings) confirm(app base.Host, gtx Context) {
	ui := app.Kit()

	title, body, action := "Turn on MCP?", mcpWarning, "Turn on MCP"

	switch section.ask {
	case askExecute:
		title, body, action = "Let MCP clients run commands?", execWarning, "Allow commands"
	case askWriteFiles:
		title, body, action = "Let MCP clients write files?", writeWarning, "Allow writing"
	}

	if section.confirmOK.Clicked(gtx) {
		policy := app.Vault().MCP()

		switch section.ask {
		case askExecute:
			policy.Execute = true
		case askWriteFiles:
			policy.Files, policy.WriteFiles = true, true
		default:
			policy.Enabled = true
		}

		section.save(app, policy)
		section.confirming = false
		return
	}

	if section.cancel.Clicked(gtx) {
		section.confirming = false
		return
	}

	closed := ui.Dialog(gtx, &section.confirmDlg, kit.DialogOpts{
		Title: title,
		Width: confirmWidth,
		Body: func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return layout.Inset{Right: 12, Top: 2}.Layout(gtx, func(gtx Context) Dimensions { return icons.Shield.Layout(gtx, 20, ui.Th.Warning) })
				}),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Color: ui.Th.TextMuted, MaxLines: 12}, body)
				}),
			)
		},
		Footer: kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &section.cancel, kit.Ghost, nil, "Cancel") },
			func(gtx Context) Dimensions { return ui.Button(gtx, &section.confirmOK, kit.Danger, nil, action) },
		),
	})

	if closed {
		section.confirming = false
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
	data, _ := json.MarshalIndent(cfg, "", "  ")
	return string(data)
})

func (dialog *Dialog) mcpPage(app base.Host, page page) []layout.FlexChild {
	ui := page.ui
	th := ui.Th
	section := &dialog.mcp
	store := app.Vault()

	main := []layout.Widget{
		page.item("Allow MCP", "Lets an MCP client start Windgate's server with “windgate mcp”. Off by default, and an imported file can never turn it on.", page.toggle(&section.enabled)),
	}

	if section.message != "" {
		main = append(main, page.note(section.message, th.Danger))
	}

	if section.enabled.Value && store.HasPassword() && !store.OSUnlock() {
		main = append(main, page.note("Your vault only opens with the master password, which an MCP client can't type. Turn on unlocking with "+vault.OSName+" in Security for MCP to work.", th.Warning))
	}

	children := []layout.FlexChild{
		page.header(settingsPages[pageMCP].title),
		page.group("Model Context Protocol", main...),
	}

	hosts := []layout.Widget{
		page.item("Reach", "Every host, or only the folders you pick.", page.segmented(&section.scope, []string{"All hosts", "Chosen folders"})),
	}

	if section.scope.Value == hostsFolders {
		folders := append([]string{vault.RootFolder}, section.allFolders(store)...)

		hosts = append(hosts, page.block(func(gtx Context) Dimensions {
			rows := make([]layout.FlexChild, 0, len(folders)+1)

			for index, folder := range folders {
				label := strings.ReplaceAll(folder, vault.FolderSep, " › ")

				if folder == vault.RootFolder {
					label = "Hosts without a folder"
				}

				rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
					in := layout.Inset{}

					if index > 0 {
						in.Top = 10
					}

					return in.Layout(gtx, func(gtx Context) Dimensions { return ui.Checkbox(gtx, section.folder(folder), label) })
				}))
			}

			if !store.MCP().Scoped() {
				rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
					return layout.Inset{Top: 12}.Layout(gtx, func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Warning, MaxLines: 2}, "No folders chosen yet, so MCP clients can't reach any host.")
					})
				}))
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}))
	}

	activity := []layout.Widget{}

	if len(section.activity) == 0 {
		activity = append(activity, page.note("Nothing yet.", th.TextMuted))
	}

	for index := len(section.activity) - 1; index >= 0; index-- {
		record := section.activity[index]
		title := record.Tool

		if record.Host != "" {
			title += " · " + record.Host
		}

		desc, tint := record.Time.Local().Format(timeLayout), th.TextMuted

		if record.Command != "" {
			desc += " · " + record.Command
		}

		if record.Path != "" {
			desc += " · " + record.Path
		}

		if record.Tunnel != "" {
			desc += " · " + record.Tunnel
		}

		if record.Outcome != windgatemcp.OutcomeOK {
			desc, tint = desc+" · "+record.Error, th.Danger
		}

		activity = append(activity, page.itemColor(title, desc, tint, nil))
	}

	perms := []layout.Widget{
		page.item("Read", "List hosts, keys and snippets, and see which keys each host accepts.", page.toggle(&section.read)),
		page.item("Change access", "Add and remove keys in a host's authorized_keys. Windgate backs the file up first and never removes the key it signs in with.", page.toggle(&section.write)),
		page.itemColor("Run commands", "Run any command or snippet on the hosts below, without a terminal and with a time limit. Every command is logged.", th.Warning, page.toggle(&section.exec)),
		page.item("Read files", "Browse folders and read files on the hosts below over SFTP.", page.toggle(&section.files)),
	}

	if section.files.Value {
		perms = append(perms, page.itemColor("Write files", "Create and replace files, never in ~/.ssh. A file is only replaced when the client asks to, and every path is logged.", th.Warning, page.toggle(&section.writes)))
	}

	perms = append(perms, page.item("Start tunnels", "Start and stop the tunnels saved for the hosts below, only those that listen on this computer. They stop after their time limit, when the client disconnects or when you turn this off.", page.toggle(&section.tunnels)))

	return append(children, layout.Rigid(func(gtx Context) Dimensions {
		return mcpReveal(ui, gtx, &section.enabled,
			page.group("Permissions", perms...),
			page.group("Hosts", hosts...),
			page.group("Connect a client",
				page.note("Add this to your MCP client's configuration:", th.TextMuted),
				page.block(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Mono: true, MaxLines: 12}, clientConfig())
				}),
				page.block(func(gtx Context) Dimensions {
					return ui.Button(gtx, &section.copy, kit.Secondary, icons.Copy, "Copy configuration")
				}),
			),
			page.group("Recent activity", activity...),
		)
	}))
}

func mcpReveal(ui *kit.Kit, gtx Context, enabled *widget.Bool, groups ...layout.FlexChild) Dimensions {
	shown := ui.Animated(gtx, kit.Key(enabled, mcpRevealKey), kit.B2F(enabled.Value), kit.Slow)

	if shown <= mcpRevealHidden {
		return Dimensions{}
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
	return Dimensions{Size: image.Pt(dims.Size.X, height)}
}
