package sftp

import (
	"image"
	"io"
	"path"
	"strings"
	"sync"
	"sync/atomic"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/edits"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

const (
	sftpMenuOpen = iota
	sftpMenuEdit
	sftpMenuDownload
	sftpMenuCopyPath
	sftpMenuRename
	sftpMenuProps
	sftpMenuSep
	sftpMenuDelete
)

type sftpConn struct {
	hostID  string
	mu      sync.Mutex
	client  *sshx.SFTP
	owner   *sshx.Client
	session *session.Session
	cwd     string
	home    string
	target  string
	entries []sshx.Entry
	loading bool
	seq     int
	err     error

	followed string
}

func (c *sftpConn) sftp() *sshx.SFTP {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.client
}

func (c *sftpConn) homeDir() string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.home
}

func (c *sftpConn) snapshot() (string, []sshx.Entry, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.cwd, c.entries, c.loading, c.err
}

type Panel struct {
	h base.Host

	connsMu sync.Mutex
	conns   map[string]*sftpConn
	wants   map[string]string

	up, reload, mkdir, upload, download, follow widget.Clickable
	find, view                                  widget.Clickable
	filter                                      widget.Editor
	filtering                                   bool
	viewMenu                                    kit.Menu
	shown                                       arranged
	path                                        widget.Editor
	list                                        kit.ScrollList
	menu                                        kit.Menu
	rows                                        map[string]*kit.Row
	sel                                         selection
	picks                                       []sshx.Entry
	actions                                     []int
	address                                     address
	trash, unselect, reconnect                  widget.Clickable
	menuRow                                     string
	lastCwd                                     string
	jobRows                                     map[int]*jobRow
	clear                                       widget.Clickable
	dismiss                                     []widget.Clickable
	drags                                       map[string]*dragTrack

	drafts    *edits.Store
	tray      tray
	flights   flights
	drawn     arranged
	uploaded  atomic.Int32
	draftRows map[string]*draftRow
	retryMu   sync.Mutex
	retries   map[string]struct{}
}

func (p *Panel) Title() string     { return "SFTP" }
func (p *Panel) Icon() *icons.Icon { return icons.TransferOutline }
func (p *Panel) Side() base.Side   { return base.Right }
func (p *Panel) Shortcut() string  { return "Alt+6" }
func (p *Panel) Refresh()          {}

func (p *Panel) conn(a base.Host) (*sftpConn, *session.Session) {
	s := a.ActiveSession()

	if s == nil || s.Kind != session.SSH {
		return nil, nil
	}

	return p.connect(a, s), s
}

func (p *Panel) connect(a base.Host, s *session.Session) *sftpConn {
	client := s.Client()

	if client == nil {
		return nil
	}

	p.connsMu.Lock()

	if p.conns == nil {
		p.conns = map[string]*sftpConn{}
	}

	c := p.conns[s.ID]

	if c != nil && c.owner == client {
		p.connsMu.Unlock()
		return c
	}

	previous := ""

	if c != nil {
		previous, _, _, _ = c.snapshot()
	}

	c = &sftpConn{owner: client, loading: true, hostID: s.HostID, session: s}
	p.conns[s.ID] = c
	p.connsMu.Unlock()

	go func() {
		sc, err := sshx.OpenSFTP(client)

		c.mu.Lock()
		c.client, c.err = sc, err
		c.loading = false
		c.mu.Unlock()

		if err == nil {
			p.load(a, c, p.start(a, c, sc, s, previous))
			p.resumePending(a, c)
			p.adoptEdits(a)
		}

		a.Invalidate()
	}()

	return c
}

func (p *Panel) start(a base.Host, c *sftpConn, client *sshx.SFTP, s *session.Session, previous string) string {
	home, err := client.Getwd()

	if err != nil || home == "" {
		home = "/"
	}

	c.mu.Lock()
	c.home = home
	c.mu.Unlock()

	_, terminal := s.Terminal().Cwd()
	host, _ := a.Vault().Host(c.hostID)
	chosen := firstSet(p.wanted(s.ID), previous, host.SFTPDir)

	if chosen == "" {
		return firstSet(terminal, home)
	}

	dir := resolvePath(chosen, home, home)

	if info, err := client.Stat(dir); err != nil || !info.IsDir() {
		a.Toasts().Error("Couldn't open "+chosen, "Showing your home folder instead.")
		return home
	}

	return dir
}

func (p *Panel) Want(sessID, dir string) {
	p.connsMu.Lock()
	defer p.connsMu.Unlock()

	if p.wants == nil {
		p.wants = map[string]string{}
	}

	p.wants[sessID] = dir
}

func (p *Panel) wanted(sessID string) string {
	p.connsMu.Lock()
	defer p.connsMu.Unlock()

	dir := p.wants[sessID]
	delete(p.wants, sessID)
	return dir
}

func (p *Panel) connFor(sessID string) *sftpConn {
	p.connsMu.Lock()
	defer p.connsMu.Unlock()

	return p.conns[sessID]
}

func (p *Panel) load(a base.Host, c *sftpConn, dir string) {
	c.mu.Lock()
	c.loading = true
	c.target = dir
	c.seq++
	seq, client := c.seq, c.client
	c.mu.Unlock()

	go func() {
		entries, err := client.List(dir)

		c.mu.Lock()

		if c.seq != seq {
			c.mu.Unlock()
			return
		}

		c.loading, c.err = false, err

		if err == nil {
			c.cwd, c.entries = dir, entries
		}

		c.target = c.cwd
		c.mu.Unlock()

		if err != nil {
			a.Toasts().Error("SFTP", err.Error())
		}

		a.Invalidate()
	}()
}

func (p *Panel) refresh(a base.Host, c *sftpConn, dir string) {
	c.mu.Lock()
	here := c.target == dir
	c.mu.Unlock()

	if here {
		p.load(a, c, dir)
	}
}

func (p *Panel) Actions(gtx C) D {
	return D{}
}

func (p *Panel) Body(gtx C) D {
	a := p.h
	k := a.Kit()
	th := a.Kit().Th
	p.path.SingleLine = true
	p.path.Submit = true

	if p.rows == nil {
		p.rows = map[string]*kit.Row{}
	}

	c, s := p.conn(a)

	if s == nil {
		return a.Kit().EmptyState(gtx, icons.Folder, "No SSH session",
			"Open an SSH connection to browse and transfer files on the server.")
	}

	if c == nil {
		if p.reconnect.Clicked(gtx) {
			s.Reconnect()
		}

		if state, _ := s.State(); state != session.Connecting {
			return k.EmptyState(gtx, icons.LucideUnplug, "Disconnected", "Reconnect to go back to this server's files.", func(gtx C) D {
				return k.Button(gtx, &p.reconnect, kit.Secondary, icons.Refresh, "Reconnect")
			})
		}

		return k.EmptyState(gtx, icons.Sync, "Connecting…", "The files show up once the session is connected.")
	}

	cwd, entries, loading, err := c.snapshot()

	if c.sftp() == nil {
		if err != nil {
			return a.Kit().EmptyState(gtx, icons.Error, "SFTP unavailable", err.Error())
		}

		return a.Kit().EmptyState(gtx, icons.Sync, "Opening SFTP…", "")
	}

	if cwd != p.lastCwd {
		p.lastCwd = cwd
		p.address.open = false
		p.sel = selection{}
		p.closeFilter()
	}

	p.followTerminal(a, c, s)
	all := len(entries)
	p.flights.sync(gtx.Now, a.Transfers().Jobs())
	flying := p.flights.to(c.hostID, cwd)
	listed, ghosts := p.flights.ghosts.with(entries, flying)
	entries = p.shown.of(entries, options(a.Settings(), p.query()))
	p.handle(a, gtx, c, cwd, entries)
	p.keys(a, gtx, c, cwd, entries)
	drawn := entries

	if len(ghosts) > 0 {
		drawn = p.drawn.of(listed, options(a.Settings(), p.query()))
	}

	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 8, Right: 8, Bottom: 6}.Layout(gtx, func(gtx C) D {
				btn := func(clk *widget.Clickable, ic *icons.Icon, label, shortcut string) layout.FlexChild {
					return layout.Rigid(func(gtx C) D {
						return tipped(k, gtx, clk, label, shortcut, kit.TipBelowStart, func(gtx C) D {
							return k.IconButtonSized(gtx, clk, ic, false, 26, 18, th.TextMuted)
						})
					})
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					btn(&p.up, icons.ArrowUp, "Parent folder", "Backspace"),
					btn(&p.reload, icons.Refresh, "Refresh", "F5"),
					btn(&p.mkdir, icons.NewFolder, "New folder", ""),
					btn(&p.upload, icons.Upload, "Upload files", ""),
					layout.Rigid(func(gtx C) D {
						if _, cwd := s.Terminal().Cwd(); cwd == "" {
							return D{}
						}

						return tipped(k, gtx, &p.follow, "Go to the terminal's folder", "", kit.TipBelowStart, func(gtx C) D {
							return k.IconButtonSized(gtx, &p.follow, icons.Terminal, false, 26, 18, th.TextMuted)
						})
					}),
					layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
					layout.Rigid(func(gtx C) D {
						return tipped(k, gtx, &p.find, "Filter", "Ctrl+F", kit.TipBelowStart, func(gtx C) D {
							return k.IconButtonSized(gtx, &p.find, icons.Search, p.filtering, 26, 18, th.TextMuted)
						})
					}),
					layout.Rigid(func(gtx C) D {
						label := "Sort and view"

						if p.viewMenu.IsOpen() {
							label = ""
						}

						dims := tipped(k, gtx, &p.view, label, "", kit.TipBelowStart, func(gtx C) D {
							return k.IconButtonSized(gtx, &p.view, icons.Tune, p.viewMenu.IsOpen(), 26, 18, th.TextMuted)
						})
						k.Menu(gtx, &p.viewMenu)
						return dims
					}),
				)
			})
		}),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 10, Right: 10, Bottom: 6}.Layout(gtx, func(gtx C) D {
				return p.pathBar(a, gtx, c, cwd)
			})
		}),
		layout.Rigid(func(gtx C) D { return p.filterField(a, gtx) }),
		layout.Rigid(func(gtx C) D {
			line := func(gtx C) D { return p.statusLine(a, gtx, entries, all, loading) }
			return p.status(a, gtx, line, len(p.sel.of(entries)) > 0)
		}),
		layout.Flexed(1, func(gtx C) D {
			area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
			event.Op(gtx.Ops, p)
			area.Pop()

			if len(drawn) == 0 && all > 0 {
				return k.EmptyState(gtx, icons.Search, "Nothing to show", "Hidden files or the filter leave out everything in this folder.")
			}

			if len(drawn) == 0 && !loading {
				return k.EmptyState(gtx, icons.FolderOpen, "This folder is empty", "Drag files onto the window or use Upload to add some.")
			}

			return k.List(gtx, &p.list, len(drawn), func(gtx C, i int) D {
				e := drawn[i]

				if _, ok := ghosts[e.Name]; ok {
					return p.ghostRow(a, gtx, e, flying[e.Name])
				}

				return p.entryRow(a, gtx, c, cwd, entries, e, flying[e.Name])
			})
		}),
	)

	return dims
}

func (p *Panel) handle(a base.Host, gtx C, c *sftpConn, cwd string, entries []sshx.Entry) {
	p.handleView(a, gtx)

	if p.follow.Clicked(gtx) {
		if _, dir := a.ActiveSession().Terminal().Cwd(); dir != "" {
			p.load(a, c, dir)
		}
	}

	if p.up.Clicked(gtx) {
		p.load(a, c, path.Dir(cwd))
	}

	if p.reload.Clicked(gtx) {
		p.load(a, c, cwd)
	}

	if p.upload.Clicked(gtx) {
		go p.uploadFiles(a, c, cwd)
	}

	if p.download.Clicked(gtx) {
		p.downloadEntries(a, c, cwd, p.sel.of(entries))
	}

	if p.mkdir.Clicked(gtx) {
		f := dialogs.NewForm(a.Kit(), "New folder", "Create", dialogs.NewField("Name", "folder", ""))
		f.OnOK = func(v []string) bool {
			name := strings.TrimSpace(v[0])

			if name == "" {
				return false
			}

			go func() {
				if err := c.sftp().Mkdir(path.Join(cwd, name)); err != nil {
					a.Toasts().Error("Couldn't create the folder", err.Error())
					return
				}

				p.refresh(a, c, cwd)
			}()
			return true
		}
		a.OpenIn(p, f)
	}

	for {
		ev, ok := p.path.Update(gtx)

		if !ok {
			break
		}

		if sub, ok := ev.(widget.SubmitEvent); ok {
			p.address.open = false
			gtx.Execute(key.FocusCmd{Tag: p})
			p.load(a, c, resolvePath(strings.TrimSpace(sub.Text), cwd, c.homeDir()))
		}
	}

	if p.trash.Clicked(gtx) {
		p.remove(a, c, cwd, p.sel.of(entries))
	}

	if p.unselect.Clicked(gtx) {
		p.sel = selection{}
	}

	if i, ok := p.menu.Chosen(); ok && len(p.picks) > 0 && i < len(p.actions) {
		e := p.picks[0]
		full := path.Join(cwd, e.Name)

		switch p.actions[i] {
		case sftpMenuOpen:
			p.load(a, c, full)
		case sftpMenuEdit:
			go p.edit(a, c, full)
		case sftpMenuDownload:
			p.downloadEntries(a, c, cwd, p.picks)
		case sftpMenuCopyPath:
			gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(paths(cwd, p.picks)))})
		case sftpMenuRename:
			p.rename(a, c, cwd, e)
		case sftpMenuProps:
			p.properties(a, c, cwd, e)
		case sftpMenuDelete:
			p.remove(a, c, cwd, p.picks)
		}
	}
}

func New(h base.Host) *Panel {
	return &Panel{h: h}
}

type (
	C = base.C
	D = base.D
)

func (p *Panel) Dir(sessID string) string {
	c := p.connFor(sessID)

	if c == nil {
		return ""
	}

	cwd, _, _, _ := c.snapshot()
	return cwd
}
