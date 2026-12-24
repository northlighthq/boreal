package sftp

import (
	"fmt"
	"path"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

func (p *Panel) keys(a base.Host, gtx C, c *sftpConn, cwd string, entries []sshx.Entry) {
	names := []key.Name{key.NameF2, key.NameDeleteForward, key.NameReturn, key.NameEnter, key.NameDeleteBackward, key.NameUpArrow, key.NameDownArrow, key.NameEscape, key.NameF5}
	filters := make([]event.Filter, len(names))

	for i, n := range names {
		f := key.Filter{Focus: p, Name: n}

		switch n {
		case key.NameReturn, key.NameEnter:
			f.Optional = key.ModAlt
		case key.NameUpArrow, key.NameDownArrow:
			f.Optional = key.ModShift
		}

		filters[i] = f
	}

	filters = append(filters,
		key.Filter{Focus: p, Name: "A", Required: key.ModShortcut},
		key.Filter{Focus: p, Name: "F", Required: key.ModShortcut},
		key.Filter{Focus: p, Name: "L", Required: key.ModShortcut},
	)

	for {
		ev, ok := gtx.Event(filters...)

		if !ok {
			break
		}

		e, ok := ev.(key.Event)

		if !ok || e.State != key.Press {
			continue
		}

		sel := -1

		for i, en := range entries {
			if en.Name == p.sel.lead {
				sel = i
			}
		}

		switch e.Name {
		case key.NameUpArrow, key.NameDownArrow:
			if len(entries) == 0 {
				continue
			}

			step := 1

			if e.Name == key.NameUpArrow {
				step = -1
			}

			next := min(max(sel+step, 0), len(entries)-1)

			if sel < 0 {
				next = 0
			}

			name := entries[next].Name

			if e.Modifiers.Contain(key.ModShift) {
				p.sel.extend(entries, name)
			} else {
				p.sel.only(name)
			}

			p.list.ScrollTo(next)
		case "A":
			p.sel.all(entries)
		case "L":
			p.editPath(gtx, cwd)
		case "F":
			p.openFilter(gtx)
		case key.NameEscape:
			p.sel = selection{}
			p.closeFilter()
		case key.NameF5:
			p.load(a, c, cwd)
		case key.NameDeleteBackward:
			p.load(a, c, path.Dir(cwd))
		}

		if sel < 0 {
			continue
		}

		en := entries[sel]

		switch e.Name {
		case key.NameF2:
			p.rename(a, c, cwd, en)
		case key.NameDeleteForward:
			p.remove(a, c, cwd, p.sel.of(entries))
		case key.NameReturn, key.NameEnter:
			if e.Modifiers.Contain(key.ModAlt) {
				p.properties(a, c, cwd, en)
				continue
			}

			if en.Folder() {
				p.load(a, c, path.Join(cwd, en.Name))
			} else {
				go p.downloadFile(a, c, path.Join(cwd, en.Name))
			}
		}
	}
}

func (p *Panel) rename(a base.Host, c *sftpConn, cwd string, e sshx.Entry) {
	f := dialogs.NewForm(a.Kit(), "Rename", "Rename", dialogs.NewField("Name", e.Name, e.Name))
	f.OnOK = func(v []string) bool {
		name := strings.TrimSpace(v[0])

		if name == "" || strings.Contains(name, "/") {
			return false
		}

		if name == e.Name {
			return true
		}

		go func() {
			if err := c.sftp().Rename(path.Join(cwd, e.Name), path.Join(cwd, name)); err != nil {
				a.Toasts().Error("Couldn't rename", err.Error())
				return
			}

			p.refresh(a, c, cwd)
		}()
		return true
	}
	a.OpenIn(p, f)
}

func (p *Panel) remove(a base.Host, c *sftpConn, cwd string, picked []sshx.Entry) {
	if len(picked) == 0 {
		return
	}

	what := "“" + picked[0].Name + "”"

	if len(picked) > 1 {
		what = fmt.Sprintf("These %d items", len(picked))
	}

	a.Open(dialogs.NewConfirm(a.Kit(), "Delete from the server?", what+" will be permanently deleted. This can't be undone.", "Delete", func() {
		go func() {
			for _, e := range picked {
				if err := c.sftp().RemoveAll(path.Join(cwd, e.Name)); err != nil {
					a.Toasts().Error("Couldn't delete "+e.Name, err.Error())
				}
			}

			p.refresh(a, c, cwd)
		}()
	}))
}
