package settings

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/mark"
	"github.com/northlighthq/windgate/internal/core/version"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const heroMarkSize = 40

type about struct {
	website, repo, issue, licenses widget.Clickable
	upgrade                        widget.Clickable
}

func (s *about) update(a base.Host, gtx C) {
	links := map[*widget.Clickable]string{
		&s.website:  version.Website,
		&s.repo:     version.Repo,
		&s.issue:    version.Repo + "/issues/new",
		&s.licenses: version.Repo + "/blob/main/THIRD_PARTY_NOTICES.md",
	}

	for clk, url := range links {
		if clk.Clicked(gtx) {
			a.OpenURL(url)
		}
	}

	if !s.upgrade.Clicked(gtx) {
		return
	}

	switch info := a.Update(); {
	case info.State == base.UpdateReady:
		a.RestartToUpdate()
	case info.State == base.UpdateAvailable, info.State == base.UpdateFailed && info.Version != "":
		a.DownloadUpdate()
	case info.State != base.UpdateChecking && info.State != base.UpdateDownloading:
		a.CheckForUpdates()
	}
}

func updateAction(info base.UpdateInfo) (*icons.Icon, string) {
	switch info.State {
	case base.UpdateChecking, base.UpdateDownloading:
		return nil, ""
	case base.UpdateAvailable:
		return icons.Download, "Download update"
	case base.UpdateReady:
		return icons.Refresh, "Restart now"
	case base.UpdateFailed:
		if info.Version != "" {
			return icons.Download, "Try again"
		}
	}

	return icons.Refresh, "Check for updates"
}

func (d *Dialog) aboutPage(a base.Host, p page) []layout.FlexChild {
	k := a.Kit()
	th := k.Th
	s := &d.about
	info := a.Update()
	updateIcon, action := updateAction(info)

	build := version.Version

	if commit := version.Commit(); commit != "" {
		build += " · " + commit
	}

	build += " · " + version.Go()

	link := func(clk *widget.Clickable, icon *icons.Icon, title, desc string) layout.Widget {
		return p.item(title, desc, func(gtx C) D {
			return k.Button(gtx, clk, kit.Ghost, icon, "Open")
		})
	}

	updateButton := func(gtx C) D {
		if action == "" {
			return D{}
		}

		return k.Button(gtx, &s.upgrade, kit.Secondary, updateIcon, action)
	}

	return []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			return heroCard(k, gtx, hero{
				art:      func(gtx C) D { return mark.Layout(gtx, th.Name, heroMarkSize) },
				title:    "Windgate",
				subtitle: "A fast, native SSH client and terminal.",
				pill:     build,
			})
		}),
		p.group("Updates",
			p.item("Status", info.Label(), updateButton),
			p.item("Check automatically", "Look for a new version in the background.", p.toggle(&d.autoUpdate)),
		),
		p.group("Links",
			link(&s.website, icons.Launch, "Website", "News, downloads and guides."),
			link(&s.repo, icons.CodeOutline, "Source code", "Windgate is open source on GitHub."),
			link(&s.issue, icons.Error, "Report a problem", "Open an issue with what went wrong."),
			link(&s.licenses, icons.File, "Licenses", "Third-party code, icons and fonts."),
		),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 2, Top: 4}.Layout(gtx, func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, "© 2026 AlesixDev · MIT License · Icons by MingCute · Fonts under the SIL Open Font License")
			})
		}),
	}
}
