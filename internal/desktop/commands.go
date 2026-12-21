package desktop

import (
	"github.com/northlighthq/boreal/internal/common/icons"
	"github.com/northlighthq/boreal/internal/common/keys"
	"github.com/northlighthq/boreal/internal/common/theme"
	"github.com/northlighthq/boreal/internal/core/sshx"
	"github.com/northlighthq/boreal/internal/core/vault"
	"github.com/northlighthq/boreal/internal/desktop/base"
	"github.com/northlighthq/boreal/internal/desktop/hosts"
	"github.com/northlighthq/boreal/internal/desktop/keychain"
	"github.com/northlighthq/boreal/internal/desktop/onboarding"
	"github.com/northlighthq/boreal/internal/desktop/palette"
	"github.com/northlighthq/boreal/internal/desktop/settings"
	"github.com/northlighthq/boreal/internal/desktop/snippets"
)

func (a *App) paletteEntries() []palette.Entry {
	var out []palette.Entry
	d := a.vault.Snapshot()

	for _, h := range d.Hosts {
		h := h
		ic, _ := base.HostIcon(a.settings, h.OS)
		out = append(out, palette.Entry{Section: "Hosts", Title: h.Title(), Detail: h.Target(), Icon: ic, Run: func() { a.Connect(h) }})
	}

	for _, s := range d.Snippets {
		s := s
		out = append(out, palette.Entry{Section: "Snippets", Title: s.Label, Detail: s.Command, Icon: icons.Snippet, Run: func() { a.RunSnippet(s, true) }})
	}

	for _, pr := range a.profiles {
		pr := pr
		out = append(out, palette.Entry{Section: "Actions", Title: "New terminal: " + pr.Name, Icon: icons.Terminal, Run: func() { a.NewLocalTab(pr) }})
	}

	actions := []struct {
		title, detail string
		icon          *icons.Icon
		run           func()
	}{
		{"New host", "Ctrl+Shift+N", icons.Add, func() { a.OpenDocked(base.Right, hosts.NewEditor(a, hosts.Defaults())) }},
		{"Generate SSH key", "", icons.Key, func() { a.OpenIn(a.tools.keys, keychain.NewGenerateKey(a)) }},
		{"Import ~/.ssh/config", "", icons.Download, func() { a.ImportSSHConfig() }},
		{"Import Bitvise profiles", "", icons.Download, a.ImportBitvise},
		{"New port forwarding rule", "", icons.Forward, func() { a.tools.show(a, a.tools.forwards) }},
		{"New snippet", "", icons.Snippet, func() { a.OpenIn(a.tools.snippets, snippets.NewEditor(a, vault.Snippet{})) }},
		{"Split right", "Ctrl+Shift+D", icons.SplitRight, func() { a.ws.split(a, true) }},
		{"Split down", "Ctrl+Shift+E", icons.SplitDown, func() { a.ws.split(a, false) }},
		{"Broadcast input to this tab", "Ctrl+Shift+B", icons.ArrowsOutline, a.toggleActiveBroadcast},
		{"Find in terminal", "Ctrl+Shift+F", icons.Search, func() {
			if pn := a.ws.activePane(); pn != nil {
				pn.view.OpenSearch()
			}
		}},
		{"Open SFTP", "Alt+6", icons.Folder, func() { a.tools.show(a, a.tools.sftp) }},
		{"Settings", "Ctrl+Alt+S", icons.Settings, func() { a.Open(settings.New(a)) }},
		{"Lock Boreal", "Ctrl+Shift+L", icons.Lock, a.LockVault},
		{"Show the introduction", "", icons.Info, func() { a.Open(onboarding.New(a)) }},
		{"Export data…", "", icons.Upload, a.ExportData},
		{"Import data…", "", icons.Download, a.ImportData},
		{"Export hosts as SSH config…", "", icons.File, a.ExportSSHConfig},
	}

	for _, act := range actions {
		out = append(out, palette.Entry{Section: "Actions", Title: act.title, Detail: keys.Label(act.detail), Icon: act.icon, Run: act.run})
	}

	for i, name := range theme.Names {
		name := name
		out = append(out, palette.Entry{Section: "Actions", Title: "Theme " + theme.Labels[i], Icon: icons.Tune, Run: func() { a.SetTheme(name) }})
	}

	return out
}

func containsAny(s, chars string) bool {
	for _, c := range chars {
		for _, r := range s {
			if r == c {
				return true
			}
		}
	}

	return false
}

func (a *App) paletteQuick(q string) (palette.Entry, bool) {
	h, ok := sshx.ParseQuickConnect(q)

	if !ok || !containsAny(q, "@.:") {
		return palette.Entry{}, false
	}

	return palette.Entry{
		Section: "Quick connect",
		Title:   "Connect to " + h.Target(),
		Icon:    icons.Launch,
		Score:   1 << 20,
		Run:     func() { a.QuickConnect(q) },
	}, true
}
