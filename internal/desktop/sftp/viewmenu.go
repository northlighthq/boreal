package sftp

import (
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	viewName = iota
	viewSize
	viewModified
	viewReverse
	viewSep
	viewHidden
	viewFollow
)

var sortBy = map[int]string{viewName: config.SFTPSortName, viewSize: config.SFTPSortSize, viewModified: config.SFTPSortModified}

func (panel *Panel) handleView(app base.Host, gtx Context) {
	if panel.find.Clicked(gtx) {
		if panel.filtering {
			panel.closeFilter()
		} else {
			panel.openFilter(gtx)
		}
	}

	settings := app.Settings()

	if panel.view.Clicked(gtx) {
		panel.viewMenu.Open([]kit.MenuItem{
			viewName:     {Label: "Sort by name", Checked: settings.SFTPSort == config.SFTPSortName},
			viewSize:     {Label: "Sort by size", Checked: settings.SFTPSort == config.SFTPSortSize},
			viewModified: {Label: "Sort by date", Checked: settings.SFTPSort == config.SFTPSortModified},
			viewReverse:  {Label: "Reverse order", Checked: settings.SFTPReverse},
			viewSep:      kit.Separator(),
			viewHidden:   {Label: "Show hidden files", Checked: !settings.SFTPHideHidden},
			viewFollow:   {Label: "Follow the terminal", Checked: settings.SFTPFollow},
		}, image.Pt(0, gtx.Dp(30)))
	}

	index, ok := panel.viewMenu.Chosen()

	if !ok {
		return
	}

	switch index {
	case viewReverse:
		settings.SFTPReverse = !settings.SFTPReverse
	case viewHidden:
		settings.SFTPHideHidden = !settings.SFTPHideHidden
	case viewFollow:
		settings.SFTPFollow = !settings.SFTPFollow
	default:
		settings.SFTPSort = sortBy[index]
	}

	app.UpdateSettings(settings)
}

func (panel *Panel) followTerminal(app base.Host, conn *sftpConn, sess *session.Session) {
	if !app.Settings().SFTPFollow {
		conn.followed = ""
		return
	}

	_, dir := sess.Terminal().Cwd()

	if dir == "" || dir == conn.followed {
		return
	}

	conn.followed = dir
	panel.load(app, conn, dir)
}

func (panel *Panel) query() string {
	if !panel.filtering {
		return ""
	}

	return strings.TrimSpace(panel.filter.Text())
}

func (panel *Panel) openFilter(gtx Context) {
	panel.filtering = true
	gtx.Execute(key.FocusCmd{Tag: &panel.filter})
}

func (panel *Panel) closeFilter() {
	panel.filtering = false
	panel.filter.SetText("")
}

func (panel *Panel) filterField(app base.Host, gtx Context) Dimensions {
	if !panel.filtering {
		return Dimensions{}
	}

	panel.filter.SingleLine = true
	panel.filter.Submit = true

	for {
		ev, ok := gtx.Event(key.Filter{Focus: &panel.filter, Name: key.NameEscape})

		if !ok {
			break
		}

		if keyEvent, ok := ev.(key.Event); ok && keyEvent.State == key.Press {
			panel.closeFilter()
			gtx.Execute(key.FocusCmd{Tag: panel})
			return Dimensions{}
		}
	}

	for {
		ev, ok := panel.filter.Update(gtx)

		if !ok {
			break
		}

		if _, ok := ev.(widget.SubmitEvent); ok {
			gtx.Execute(key.FocusCmd{Tag: panel})
		}
	}

	return layout.Inset{Left: 10, Right: 10, Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
		return app.Kit().Field(gtx, &panel.filter, kit.FieldOpts{Icon: icons.Search, Hint: "Filter this folder"})
	})
}
