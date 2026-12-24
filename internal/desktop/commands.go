package desktop

import (
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/hosts"
	"github.com/northlighthq/windgate/internal/desktop/keychain"
	"github.com/northlighthq/windgate/internal/desktop/onboarding"
	"github.com/northlighthq/windgate/internal/desktop/palette"
	"github.com/northlighthq/windgate/internal/desktop/snippets"
)

func (app *App) paletteEntries() []palette.Entry {
	var out []palette.Entry
	data := app.vault.Snapshot()

	for _, host := range data.Hosts {
		candidate := host
		ic, _ := base.HostIcon(app.settings, candidate.OS)
		out = append(out, palette.Entry{Section: "Hosts", Title: candidate.Title(), Detail: candidate.Target(), Icon: ic, Run: func() { app.Connect(candidate) }})
	}

	for _, snippet := range data.Snippets {
		saved := snippet
		out = append(out, palette.Entry{Section: "Snippets", Title: saved.Label, Detail: saved.Command, Icon: icons.Snippet, Run: func() { app.RunSnippet(saved, true) }})
	}

	for _, pr := range app.profiles {
		pr := pr
		out = append(out, palette.Entry{Section: "Actions", Title: "New terminal: " + pr.Name, Icon: icons.Terminal, Run: func() { app.NewLocalTab(pr) }})
	}

	actions := []struct {
		title, detail string
		icon          *icons.Icon
		run           func()
	}{
		{"New host", "Ctrl+Shift+N", icons.Add, func() { app.OpenDocked(base.Right, hosts.NewEditor(app, hosts.Defaults())) }},
		{"Generate SSH key", "", icons.Key, func() { app.OpenIn(app.tools.keys, keychain.NewGenerateKey(app)) }},
		{"Import ~/.ssh/config", "", icons.Download, func() { app.ImportSSHConfig() }},
		{"Import Bitvise profiles", "", icons.Download, app.ImportBitvise},
		{"New port forwarding rule", "", icons.Forward, func() { app.tools.show(app, app.tools.forwards) }},
		{"New snippet", "", icons.Snippet, func() { app.OpenIn(app.tools.snippets, snippets.NewEditor(app, vault.Snippet{})) }},
		{"Split right", "Ctrl+Shift+D", icons.SplitRight, func() { app.ws.split(app, true) }},
		{"Split down", "Ctrl+Shift+E", icons.SplitDown, func() { app.ws.split(app, false) }},
		{"Broadcast input to this tab", "Ctrl+Shift+B", icons.ArrowsOutline, app.toggleActiveBroadcast},
		{"Find in terminal", "Ctrl+Shift+F", icons.Search, func() {
			if pn := app.ws.activePane(); pn != nil {
				app.hideSettings()
				pn.view.OpenSearch()
			}
		}},
		{"Open SFTP", "Alt+6", icons.Folder, func() { app.tools.show(app, app.tools.sftp) }},
		{"Settings", "Ctrl+Alt+S", icons.Settings, func() { app.OpenSettings() }},
		{"Lock Windgate", "Ctrl+Shift+L", icons.Lock, app.LockVault},
		{"Show the introduction", "", icons.Info, func() { app.Open(onboarding.New(app)) }},
		{"Export data…", "", icons.Upload, app.ExportData},
		{"Import data…", "", icons.Download, app.ImportData},
		{"Export hosts as SSH config…", "", icons.File, app.ExportSSHConfig},
	}

	for _, act := range actions {
		out = append(out, palette.Entry{Section: "Actions", Title: act.title, Detail: keys.Label(act.detail), Icon: act.icon, Run: act.run})
	}

	for index, name := range theme.Names {
		name := name
		out = append(out, palette.Entry{Section: "Actions", Title: "Theme " + theme.Labels[index], Icon: icons.Tune, Run: func() { app.SetTheme(name) }})
	}

	return out
}

func containsAny(text, chars string) bool {
	for _, char := range chars {
		for _, letter := range text {
			if letter == char {
				return true
			}
		}
	}

	return false
}

func (app *App) paletteQuick(query string) (palette.Entry, bool) {
	host, ok := sshx.ParseQuickConnect(query)

	if !ok || !containsAny(query, "@.:") {
		return palette.Entry{}, false
	}

	return palette.Entry{
		Section: "Quick connect",
		Title:   "Connect to " + host.Target(),
		Icon:    icons.Launch,
		Score:   1 << 20,
		Run:     func() { app.QuickConnect(query) },
	}, true
}
