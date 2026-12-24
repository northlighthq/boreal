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

func (p *Panel) handleView(a base.Host, gtx C) {
	if p.find.Clicked(gtx) {
		if p.filtering {
			p.closeFilter()
		} else {
			p.openFilter(gtx)
		}
	}

	s := a.Settings()

	if p.view.Clicked(gtx) {
		p.viewMenu.Open([]kit.MenuItem{
			viewName:     {Label: "Sort by name", Checked: s.SFTPSort == config.SFTPSortName},
			viewSize:     {Label: "Sort by size", Checked: s.SFTPSort == config.SFTPSortSize},
			viewModified: {Label: "Sort by date", Checked: s.SFTPSort == config.SFTPSortModified},
			viewReverse:  {Label: "Reverse order", Checked: s.SFTPReverse},
			viewSep:      kit.Separator(),
			viewHidden:   {Label: "Show hidden files", Checked: !s.SFTPHideHidden},
			viewFollow:   {Label: "Follow the terminal", Checked: s.SFTPFollow},
		}, image.Pt(0, gtx.Dp(30)))
	}

	i, ok := p.viewMenu.Chosen()

	if !ok {
		return
	}

	switch i {
	case viewReverse:
		s.SFTPReverse = !s.SFTPReverse
	case viewHidden:
		s.SFTPHideHidden = !s.SFTPHideHidden
	case viewFollow:
		s.SFTPFollow = !s.SFTPFollow
	default:
		s.SFTPSort = sortBy[i]
	}

	a.UpdateSettings(s)
}

func (p *Panel) followTerminal(a base.Host, c *sftpConn, s *session.Session) {
	if !a.Settings().SFTPFollow {
		c.followed = ""
		return
	}

	_, dir := s.Terminal().Cwd()

	if dir == "" || dir == c.followed {
		return
	}

	c.followed = dir
	p.load(a, c, dir)
}

func (p *Panel) query() string {
	if !p.filtering {
		return ""
	}

	return strings.TrimSpace(p.filter.Text())
}

func (p *Panel) openFilter(gtx C) {
	p.filtering = true
	gtx.Execute(key.FocusCmd{Tag: &p.filter})
}

func (p *Panel) closeFilter() {
	p.filtering = false
	p.filter.SetText("")
}

func (p *Panel) filterField(a base.Host, gtx C) D {
	if !p.filtering {
		return D{}
	}

	p.filter.SingleLine = true
	p.filter.Submit = true

	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.filter, Name: key.NameEscape})

		if !ok {
			break
		}

		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			p.closeFilter()
			gtx.Execute(key.FocusCmd{Tag: p})
			return D{}
		}
	}

	for {
		ev, ok := p.filter.Update(gtx)

		if !ok {
			break
		}

		if _, ok := ev.(widget.SubmitEvent); ok {
			gtx.Execute(key.FocusCmd{Tag: p})
		}
	}

	return layout.Inset{Left: 10, Right: 10, Bottom: 6}.Layout(gtx, func(gtx C) D {
		return a.Kit().Field(gtx, &p.filter, kit.FieldOpts{Icon: icons.Search, Hint: "Filter this folder"})
	})
}
