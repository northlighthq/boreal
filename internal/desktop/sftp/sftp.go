package sftp

import (
	"fmt"
	"image"
	"io"
	"path"
	"strings"
	"sync"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/edits"
	"github.com/northlighthq/windgate/internal/core/format"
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
	menuRow                                     string
	lastCwd                                     string
	jobRows                                     map[int]*jobRow
	clear                                       widget.Clickable
	dismiss                                     []widget.Clickable
	drags                                       map[string]*dragTrack

	drafts    *edits.Store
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
		return a.Kit().EmptyState(gtx, icons.Sync, "Waiting for connection…", "The panel activates once the session is connected.")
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
		p.path.SetText(cwd)
		p.sel = selection{}
		p.closeFilter()
	}

	p.followTerminal(a, c, s)
	all := len(entries)
	entries = p.shown.of(entries, options(a.Settings(), p.query()))
	p.handle(a, gtx, c, cwd, entries)
	p.keys(a, gtx, c, cwd, entries)

	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 8, Right: 8, Bottom: 6}.Layout(gtx, func(gtx C) D {
				btn := func(clk *widget.Clickable, ic *icons.Icon) layout.FlexChild {
					return layout.Rigid(func(gtx C) D {
						return k.IconButtonSized(gtx, clk, ic, false, 26, 18, th.TextMuted)
					})
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					btn(&p.up, icons.ArrowUp),
					btn(&p.reload, icons.Refresh),
					btn(&p.mkdir, icons.NewFolder),
					btn(&p.upload, icons.Upload),
					btn(&p.download, icons.Download),
					layout.Rigid(func(gtx C) D {
						if _, cwd := s.Terminal().Cwd(); cwd == "" {
							return D{}
						}

						return k.IconButtonSized(gtx, &p.follow, icons.Terminal, false, 26, 18, th.TextMuted)
					}),
					layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
					layout.Rigid(func(gtx C) D {
						return k.IconButtonSized(gtx, &p.find, icons.Search, p.filtering, 26, 18, th.TextMuted)
					}),
					layout.Rigid(func(gtx C) D {
						dims := k.IconButtonSized(gtx, &p.view, icons.Tune, p.viewMenu.IsOpen(), 26, 18, th.TextMuted)
						k.Menu(gtx, &p.viewMenu)
						return dims
					}),
				)
			})
		}),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 10, Right: 10, Bottom: 6}.Layout(gtx, func(gtx C) D {
				fit := max(gtx.Constraints.Max.X-gtx.Dp(pathChrome), 0) * monoAdvanceDen / (max(gtx.Sp(th.TextSize), 1) * monoAdvanceNum)
				return k.Field(gtx, &p.path, kit.FieldOpts{Mono: true, Icon: icons.FolderOpen, Display: func(path string) string { return pathTail(path, fit) }})
			})
		}),
		layout.Rigid(func(gtx C) D { return p.filterField(a, gtx) }),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 14, Right: 14, Bottom: 6}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextFaint, MaxLines: 1}, summary(p.sel.of(entries), len(entries), all, loading))
			})
		}),
		layout.Flexed(1, func(gtx C) D {
			area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
			event.Op(gtx.Ops, p)
			area.Pop()

			if len(entries) == 0 && all > 0 {
				return k.EmptyState(gtx, icons.Search, "Nothing to show", "Hidden files or the filter leave out everything in this folder.")
			}

			if len(entries) == 0 && !loading {
				return k.EmptyState(gtx, icons.FolderOpen, "This folder is empty", "Drag files onto the window or use Upload to add some.")
			}

			return k.List(gtx, &p.list, len(entries), func(gtx C, i int) D {
				return p.entryRow(a, gtx, c, cwd, entries, entries[i])
			})
		}),
		layout.Rigid(func(gtx C) D { return p.transfers(a, gtx) }),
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
			p.load(a, c, resolvePath(strings.TrimSpace(sub.Text), cwd, c.homeDir()))
		}
	}

	if i, ok := p.menu.Chosen(); ok && len(p.picks) > 0 {
		e := p.picks[0]
		full := path.Join(cwd, e.Name)

		switch i {
		case sftpMenuOpen:
			if e.Folder() {
				p.load(a, c, full)
			} else {
				go p.downloadFile(a, c, full)
			}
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

func (p *Panel) entryRow(a base.Host, gtx C, c *sftpConn, cwd string, entries []sshx.Entry, e sshx.Entry) D {
	k := a.Kit()
	th := a.Kit().Th

	r := p.rows[e.Name]

	if r == nil {
		r = &kit.Row{}
		p.rows[e.Name] = r
	}

	ev := r.Update(gtx)

	if ev.Click {
		p.sel.click(entries, e.Name, ev.Modifiers)
		gtx.Execute(key.FocusCmd{Tag: p})
	}

	if ev.DoubleClick && ev.Modifiers == 0 {
		if e.Folder() {
			p.load(a, c, path.Join(cwd, e.Name))
		} else {
			go p.downloadFile(a, c, path.Join(cwd, e.Name))
		}
	}

	if ev.Context {
		if !p.sel.has(e.Name) {
			p.sel.only(e.Name)
		}

		p.picks = p.sel.of(entries)
		many := len(p.picks) > 1
		open, download, copyPath := "Download", "Download…", "Copy path"

		if e.Folder() {
			open = "Open"
		}

		if many {
			download, copyPath = fmt.Sprintf("Download %d items", len(p.picks)), "Copy paths"
		}

		p.menu.Open([]kit.MenuItem{
			sftpMenuOpen:     {Label: open, Icon: icons.FolderOpen, Disabled: many},
			sftpMenuEdit:     {Label: "Edit", Icon: icons.Edit, Disabled: many || e.Folder()},
			sftpMenuDownload: {Label: download, Icon: icons.Download},
			sftpMenuCopyPath: {Label: copyPath, Icon: icons.Copy},
			sftpMenuRename:   {Label: "Rename", Icon: icons.Edit, Shortcut: "F2", Disabled: many},
			sftpMenuProps:    {Label: "Properties", Icon: icons.Settings, Shortcut: "Alt+Enter", Disabled: many},
			sftpMenuSep:      kit.Separator(),
			sftpMenuDelete:   {Label: "Delete", Icon: icons.Delete, Danger: true, Shortcut: "Del"},
		}, ev.At.Add(image.Pt(0, gtx.Dp(4))))
		p.menuRow = e.Name
	}

	ic, col := entryStyle(th, e)

	dims := k.Row(gtx, r, kit.RowOpts{Selected: p.sel.has(e.Name), Focused: true, Height: 46}, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return ic.Layout(gtx, 16, col) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx C) D {
				w := font.Normal

				if e.Folder() {
					w = font.Medium
				}

				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D { return k.Label(gtx, kit.TextStyle{Weight: w, MaxLines: 1}, e.Name) }),
							layout.Rigid(func(gtx C) D {
								if e.Folder() {
									return D{}
								}

								return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, format.Size(e.Size))
							}),
						)
					}),
					layout.Rigid(kit.Gap(2)),
					layout.Rigid(func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D {
								return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextFaint}, format.FileTime(e.ModTime))
							}),
							layout.Rigid(func(gtx C) D {
								return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextFaint, Mono: true}, e.Mode.Perm().String())
							}),
						)
					}),
				)
			}),
		)
	})

	p.trackDrag(a, gtx, c, cwd, e, dims.Size)

	if p.menuRow == e.Name {
		k.Menu(gtx, &p.menu)
	}

	return dims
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

const (
	pathChrome     = unit.Dp(48)
	monoAdvanceNum = 3
	monoAdvanceDen = 5
	pathEllipsis   = "…"
)

func pathTail(path string, fit int) string {
	runes := []rune(path)

	if fit <= 1 || len(runes) <= fit {
		return path
	}

	tail := string(runes[len(runes)-fit+1:])

	if cut := strings.Index(tail, "/"); cut > 0 {
		tail = tail[cut:]
	}

	return pathEllipsis + tail
}
