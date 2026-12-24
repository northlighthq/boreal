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

func (conn *sftpConn) sftp() *sshx.SFTP {
	conn.mu.Lock()
	defer conn.mu.Unlock()

	return conn.client
}

func (conn *sftpConn) homeDir() string {
	conn.mu.Lock()
	defer conn.mu.Unlock()

	return conn.home
}

func (conn *sftpConn) snapshot() (string, []sshx.Entry, bool, error) {
	conn.mu.Lock()
	defer conn.mu.Unlock()

	return conn.cwd, conn.entries, conn.loading, conn.err
}

type Panel struct {
	app base.Host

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

func (panel *Panel) Title() string     { return "SFTP" }
func (panel *Panel) Icon() *icons.Icon { return icons.TransferOutline }
func (panel *Panel) Side() base.Side   { return base.Right }
func (panel *Panel) Shortcut() string  { return "Alt+6" }
func (panel *Panel) Refresh()          {}

func (panel *Panel) conn(app base.Host) (*sftpConn, *session.Session) {
	sess := app.ActiveSession()

	if sess == nil || sess.Kind != session.SSH {
		return nil, nil
	}

	return panel.connect(app, sess), sess
}

func (panel *Panel) connect(app base.Host, sess *session.Session) *sftpConn {
	client := sess.Client()

	if client == nil {
		return nil
	}

	panel.connsMu.Lock()

	if panel.conns == nil {
		panel.conns = map[string]*sftpConn{}
	}

	conn := panel.conns[sess.ID]

	if conn != nil && conn.owner == client {
		panel.connsMu.Unlock()
		return conn
	}

	previous := ""

	if conn != nil {
		previous, _, _, _ = conn.snapshot()
	}

	conn = &sftpConn{owner: client, loading: true, hostID: sess.HostID, session: sess}
	panel.conns[sess.ID] = conn
	panel.connsMu.Unlock()

	go func() {
		sc, err := sshx.OpenSFTP(client)

		conn.mu.Lock()
		conn.client, conn.err = sc, err
		conn.loading = false
		conn.mu.Unlock()

		if err == nil {
			panel.load(app, conn, panel.start(app, conn, sc, sess, previous))
			panel.resumePending(app, conn)
			panel.adoptEdits(app)
		}

		app.Invalidate()
	}()

	return conn
}

func (panel *Panel) start(app base.Host, conn *sftpConn, client *sshx.SFTP, sess *session.Session, previous string) string {
	home, err := client.Getwd()

	if err != nil || home == "" {
		home = "/"
	}

	conn.mu.Lock()
	conn.home = home
	conn.mu.Unlock()

	_, terminal := sess.Terminal().Cwd()
	host, _ := app.Vault().Host(conn.hostID)
	chosen := firstSet(panel.wanted(sess.ID), previous, host.SFTPDir)

	if chosen == "" {
		return firstSet(terminal, home)
	}

	dir := resolvePath(chosen, home, home)

	if info, err := client.Stat(dir); err != nil || !info.IsDir() {
		app.Toasts().Error("Couldn't open "+chosen, "Showing your home folder instead.")
		return home
	}

	return dir
}

func (panel *Panel) Want(sessID, dir string) {
	panel.connsMu.Lock()
	defer panel.connsMu.Unlock()

	if panel.wants == nil {
		panel.wants = map[string]string{}
	}

	panel.wants[sessID] = dir
}

func (panel *Panel) wanted(sessID string) string {
	panel.connsMu.Lock()
	defer panel.connsMu.Unlock()

	dir := panel.wants[sessID]
	delete(panel.wants, sessID)
	return dir
}

func (panel *Panel) connFor(sessID string) *sftpConn {
	panel.connsMu.Lock()
	defer panel.connsMu.Unlock()

	return panel.conns[sessID]
}

func (panel *Panel) load(app base.Host, conn *sftpConn, dir string) {
	conn.mu.Lock()
	conn.loading = true
	conn.target = dir
	conn.seq++
	seq, client := conn.seq, conn.client
	conn.mu.Unlock()

	go func() {
		entries, err := client.List(dir)

		conn.mu.Lock()

		if conn.seq != seq {
			conn.mu.Unlock()
			return
		}

		conn.loading, conn.err = false, err

		if err == nil {
			conn.cwd, conn.entries = dir, entries
		}

		conn.target = conn.cwd
		conn.mu.Unlock()

		if err != nil {
			app.Toasts().Error("SFTP", err.Error())
		}

		app.Invalidate()
	}()
}

func (panel *Panel) refresh(app base.Host, conn *sftpConn, dir string) {
	conn.mu.Lock()
	here := conn.target == dir
	conn.mu.Unlock()

	if here {
		panel.load(app, conn, dir)
	}
}

func (panel *Panel) Actions(gtx Context) Dimensions {
	return Dimensions{}
}

func (panel *Panel) Body(gtx Context) Dimensions {
	app := panel.app
	ui := app.Kit()
	th := app.Kit().Th
	panel.path.SingleLine = true
	panel.path.Submit = true

	if panel.rows == nil {
		panel.rows = map[string]*kit.Row{}
	}

	conn, sess := panel.conn(app)

	if sess == nil {
		return app.Kit().EmptyState(gtx, icons.Folder, "No SSH session",
			"Open an SSH connection to browse and transfer files on the server.")
	}

	if conn == nil {
		if panel.reconnect.Clicked(gtx) {
			sess.Reconnect()
		}

		if state, _ := sess.State(); state != session.Connecting {
			return ui.EmptyState(gtx, icons.LucideUnplug, "Disconnected", "Reconnect to go back to this server's files.", func(gtx Context) Dimensions {
				return ui.Button(gtx, &panel.reconnect, kit.Secondary, icons.Refresh, "Reconnect")
			})
		}

		return ui.EmptyState(gtx, icons.Sync, "Connecting…", "The files show up once the session is connected.")
	}

	cwd, entries, loading, err := conn.snapshot()

	if conn.sftp() == nil {
		if err != nil {
			return app.Kit().EmptyState(gtx, icons.Error, "SFTP unavailable", err.Error())
		}

		return app.Kit().EmptyState(gtx, icons.Sync, "Opening SFTP…", "")
	}

	if cwd != panel.lastCwd {
		panel.lastCwd = cwd
		panel.address.open = false
		panel.sel = selection{}
		panel.closeFilter()
	}

	panel.followTerminal(app, conn, sess)
	all := len(entries)
	panel.flights.sync(gtx.Now, app.Transfers().Jobs())
	flying := panel.flights.to(conn.hostID, cwd)
	listed, ghosts := panel.flights.ghosts.with(entries, flying)
	entries = panel.shown.of(entries, options(app.Settings(), panel.query()))
	panel.handle(app, gtx, conn, cwd, entries)
	panel.keys(app, gtx, conn, cwd, entries)
	drawn := entries

	if len(ghosts) > 0 {
		drawn = panel.drawn.of(listed, options(app.Settings(), panel.query()))
	}

	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 8, Right: 8, Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
				btn := func(clk *widget.Clickable, ic *icons.Icon, label, shortcut string) layout.FlexChild {
					return layout.Rigid(func(gtx Context) Dimensions {
						return tipped(ui, gtx, clk, label, shortcut, kit.TipBelowStart, func(gtx Context) Dimensions {
							return ui.IconButtonSized(gtx, clk, ic, false, 26, 18, th.TextMuted)
						})
					})
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					btn(&panel.up, icons.ArrowUp, "Parent folder", "Backspace"),
					btn(&panel.reload, icons.Refresh, "Refresh", "F5"),
					btn(&panel.mkdir, icons.NewFolder, "New folder", ""),
					btn(&panel.upload, icons.Upload, "Upload files", ""),
					layout.Rigid(func(gtx Context) Dimensions {
						if _, cwd := sess.Terminal().Cwd(); cwd == "" {
							return Dimensions{}
						}

						return tipped(ui, gtx, &panel.follow, "Go to the terminal's folder", "", kit.TipBelowStart, func(gtx Context) Dimensions {
							return ui.IconButtonSized(gtx, &panel.follow, icons.Terminal, false, 26, 18, th.TextMuted)
						})
					}),
					layout.Flexed(1, func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
					layout.Rigid(func(gtx Context) Dimensions {
						return tipped(ui, gtx, &panel.find, "Filter", "Ctrl+F", kit.TipBelowStart, func(gtx Context) Dimensions {
							return ui.IconButtonSized(gtx, &panel.find, icons.Search, panel.filtering, 26, 18, th.TextMuted)
						})
					}),
					layout.Rigid(func(gtx Context) Dimensions {
						label := "Sort and view"

						if panel.viewMenu.IsOpen() {
							label = ""
						}

						dims := tipped(ui, gtx, &panel.view, label, "", kit.TipBelowStart, func(gtx Context) Dimensions {
							return ui.IconButtonSized(gtx, &panel.view, icons.Tune, panel.viewMenu.IsOpen(), 26, 18, th.TextMuted)
						})
						ui.Menu(gtx, &panel.viewMenu)
						return dims
					}),
				)
			})
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 10, Right: 10, Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
				return panel.pathBar(app, gtx, conn, cwd)
			})
		}),
		layout.Rigid(func(gtx Context) Dimensions { return panel.filterField(app, gtx) }),
		layout.Rigid(func(gtx Context) Dimensions {
			line := func(gtx Context) Dimensions { return panel.statusLine(app, gtx, entries, all, loading) }
			return panel.status(app, gtx, line, len(panel.sel.of(entries)) > 0)
		}),
		layout.Flexed(1, func(gtx Context) Dimensions {
			area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
			event.Op(gtx.Ops, panel)
			area.Pop()

			if len(drawn) == 0 && all > 0 {
				return ui.EmptyState(gtx, icons.Search, "Nothing to show", "Hidden files or the filter leave out everything in this folder.")
			}

			if len(drawn) == 0 && !loading {
				return ui.EmptyState(gtx, icons.FolderOpen, "This folder is empty", "Drag files onto the window or use Upload to add some.")
			}

			return ui.List(gtx, &panel.list, len(drawn), func(gtx Context, index int) Dimensions {
				entry := drawn[index]

				if _, ok := ghosts[entry.Name]; ok {
					return panel.ghostRow(app, gtx, entry, flying[entry.Name])
				}

				return panel.entryRow(app, gtx, conn, cwd, entries, entry, flying[entry.Name])
			})
		}),
	)

	return dims
}

func (panel *Panel) handle(app base.Host, gtx Context, conn *sftpConn, cwd string, entries []sshx.Entry) {
	panel.handleView(app, gtx)

	if panel.follow.Clicked(gtx) {
		if _, dir := app.ActiveSession().Terminal().Cwd(); dir != "" {
			panel.load(app, conn, dir)
		}
	}

	if panel.up.Clicked(gtx) {
		panel.load(app, conn, path.Dir(cwd))
	}

	if panel.reload.Clicked(gtx) {
		panel.load(app, conn, cwd)
	}

	if panel.upload.Clicked(gtx) {
		go panel.uploadFiles(app, conn, cwd)
	}

	if panel.download.Clicked(gtx) {
		panel.downloadEntries(app, conn, cwd, panel.sel.of(entries))
	}

	if panel.mkdir.Clicked(gtx) {
		form := dialogs.NewForm(app.Kit(), "New folder", "Create", dialogs.NewField("Name", "folder", ""))
		form.OnOK = func(values []string) bool {
			name := strings.TrimSpace(values[0])

			if name == "" {
				return false
			}

			go func() {
				if err := conn.sftp().Mkdir(path.Join(cwd, name)); err != nil {
					app.Toasts().Error("Couldn't create the folder", err.Error())
					return
				}

				panel.refresh(app, conn, cwd)
			}()
			return true
		}
		app.OpenIn(panel, form)
	}

	for {
		ev, ok := panel.path.Update(gtx)

		if !ok {
			break
		}

		if sub, ok := ev.(widget.SubmitEvent); ok {
			panel.address.open = false
			gtx.Execute(key.FocusCmd{Tag: panel})
			panel.load(app, conn, resolvePath(strings.TrimSpace(sub.Text), cwd, conn.homeDir()))
		}
	}

	if panel.trash.Clicked(gtx) {
		panel.remove(app, conn, cwd, panel.sel.of(entries))
	}

	if panel.unselect.Clicked(gtx) {
		panel.sel = selection{}
	}

	if index, ok := panel.menu.Chosen(); ok && len(panel.picks) > 0 && index < len(panel.actions) {
		entry := panel.picks[0]
		full := path.Join(cwd, entry.Name)

		switch panel.actions[index] {
		case sftpMenuOpen:
			panel.load(app, conn, full)
		case sftpMenuEdit:
			go panel.edit(app, conn, full)
		case sftpMenuDownload:
			panel.downloadEntries(app, conn, cwd, panel.picks)
		case sftpMenuCopyPath:
			gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(paths(cwd, panel.picks)))})
		case sftpMenuRename:
			panel.rename(app, conn, cwd, entry)
		case sftpMenuProps:
			panel.properties(app, conn, cwd, entry)
		case sftpMenuDelete:
			panel.remove(app, conn, cwd, panel.picks)
		}
	}
}

func New(app base.Host) *Panel {
	return &Panel{app: app}
}

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)

func (panel *Panel) Dir(sessID string) string {
	conn := panel.connFor(sessID)

	if conn == nil {
		return ""
	}

	cwd, _, _, _ := conn.snapshot()
	return cwd
}
