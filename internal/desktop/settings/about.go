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

func (section *about) update(app base.Host, gtx Context) {
	links := map[*widget.Clickable]string{
		&section.website:  version.Website,
		&section.repo:     version.Repo,
		&section.issue:    version.Repo + "/issues/new",
		&section.licenses: version.Repo + "/blob/main/THIRD_PARTY_NOTICES.md",
	}

	for clk, url := range links {
		if clk.Clicked(gtx) {
			app.OpenURL(url)
		}
	}

	if !section.upgrade.Clicked(gtx) {
		return
	}

	switch info := app.Update(); {
	case info.State == base.UpdateReady:
		app.RestartToUpdate()
	case info.State == base.UpdateAvailable, info.State == base.UpdateFailed && info.Version != "":
		app.DownloadUpdate()
	case info.State != base.UpdateChecking && info.State != base.UpdateDownloading:
		app.CheckForUpdates()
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

func (dialog *Dialog) aboutPage(app base.Host, page page) []layout.FlexChild {
	ui := app.Kit()
	th := ui.Th
	section := &dialog.about
	info := app.Update()
	updateIcon, action := updateAction(info)

	build := version.Version

	if commit := version.Commit(); commit != "" {
		build += " · " + commit
	}

	build += " · " + version.Go()

	link := func(clk *widget.Clickable, icon *icons.Icon, title, desc string) layout.Widget {
		return page.item(title, desc, func(gtx Context) Dimensions {
			return ui.Button(gtx, clk, kit.Ghost, icon, "Open")
		})
	}

	updateButton := func(gtx Context) Dimensions {
		if action == "" {
			return Dimensions{}
		}

		return ui.Button(gtx, &section.upgrade, kit.Secondary, updateIcon, action)
	}

	return []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions {
			return heroCard(ui, gtx, hero{
				art:      func(gtx Context) Dimensions { return mark.Layout(gtx, th.Name, heroMarkSize) },
				title:    "Windgate",
				subtitle: "A fast, native SSH client and terminal.",
				pill:     build,
			})
		}),
		page.group("Updates",
			page.item("Status", info.Label(), updateButton),
			page.item("Check automatically", "Look for a new version in the background.", page.toggle(&dialog.autoUpdate)),
		),
		page.group("Links",
			link(&section.website, icons.Launch, "Website", "News, downloads and guides."),
			link(&section.repo, icons.CodeOutline, "Source code", "Windgate is open source on GitHub."),
			link(&section.issue, icons.Error, "Report a problem", "Open an issue with what went wrong."),
			link(&section.licenses, icons.File, "Licenses", "Third-party code, icons and fonts."),
		),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 2, Top: 4}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, "© 2026 AlesixDev · MIT License · Icons by MingCute · Fonts under the SIL Open Font License")
			})
		}),
	}
}
