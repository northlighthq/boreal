package sftp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/format"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	dirSizeLimit = 200_000
	propsWidth   = 460
	propsLabel   = unit.Dp(96)
	permColumn   = unit.Dp(72)
)

var errNoConnection = errors.New("the SFTP connection is closed")

var (
	permClasses = []string{"Owner", "Group", "Others"}
	permRights  = []string{"Read", "Write", "Execute"}
)

type properties struct {
	app   base.Host
	panel *Panel
	conn  *sftpConn
	cwd   string
	name  string

	mu     sync.Mutex
	props  sshx.Props
	names  sshx.Names
	usage  sshx.DirUsage
	sizing bool
	loaded bool
	err    error

	cancel  context.CancelFunc
	perms   [9]widget.Bool
	octal   widget.Editor
	owner   widget.Editor
	group   widget.Editor
	inside  widget.Bool
	lastOct string
	filled  bool

	dlg    kit.Dialog
	ok     widget.Clickable
	close  widget.Clickable
	saving atomic.Bool
	done   atomic.Bool
}

func (panel *Panel) properties(app base.Host, conn *sftpConn, cwd string, entry sshx.Entry) {
	ctx, cancel := context.WithCancel(context.Background())
	sheet := &properties{app: app, panel: panel, conn: conn, cwd: cwd, name: entry.Name, cancel: cancel}
	sheet.octal.SingleLine, sheet.owner.SingleLine, sheet.group.SingleLine = true, true, true
	app.OpenIn(panel, sheet)
	go sheet.load(ctx)
}

func (properties *properties) Dialog() *kit.Dialog {
	return &properties.dlg
}

func (properties *properties) full() string {
	return path.Join(properties.cwd, properties.name)
}

func (properties *properties) load(ctx context.Context) {
	files := properties.conn.sftp()

	if files == nil {
		properties.set(func() { properties.err, properties.loaded = errNoConnection, true })
		return
	}

	pr, err := files.Props(properties.full())
	names := files.Names()
	properties.set(func() {
		properties.props, properties.names, properties.err, properties.loaded, properties.sizing = pr, names, err, true, err == nil && pr.IsDir && !pr.IsLink
	})

	if err != nil || !pr.IsDir || pr.IsLink {
		return
	}

	dirUsage, err := files.DirSize(ctx, properties.full(), dirSizeLimit, func(dirUsage sshx.DirUsage) { properties.set(func() { properties.usage = dirUsage }) })

	if ctx.Err() != nil {
		return
	}

	properties.set(func() {
		properties.usage, properties.sizing = dirUsage, false

		if err != nil {
			properties.err = err
		}
	})
}

func (properties *properties) set(fn func()) {
	properties.mu.Lock()
	fn()
	properties.mu.Unlock()
	properties.app.Invalidate()
}

func (properties *properties) snapshot() (sshx.Props, sshx.Names, sshx.DirUsage, bool, bool, error) {
	properties.mu.Lock()
	defer properties.mu.Unlock()

	return properties.props, properties.names, properties.usage, properties.sizing, properties.loaded, properties.err
}

func (properties *properties) fill(pr sshx.Props, names sshx.Names) {
	properties.filled = true
	properties.setPerms(pr.Mode)
	properties.lastOct = sshx.FormatMode(pr.Mode)
	properties.octal.SetText(properties.lastOct)
	properties.owner.SetText(names.User(pr.UID))
	properties.group.SetText(names.Group(pr.GID))
}

func (properties *properties) setPerms(mode os.FileMode) {
	for index := range properties.perms {
		properties.perms[index].Value = mode.Perm()&(1<<(8-index)) != 0
	}
}

func (properties *properties) mode(base os.FileMode) os.FileMode {
	mode := base &^ os.ModePerm

	for index := range properties.perms {
		if properties.perms[index].Value {
			mode |= 1 << (8 - index)
		}
	}

	return mode
}

func (properties *properties) sync(gtx Context, pr sshx.Props) {
	changed := false

	for index := range properties.perms {
		if properties.perms[index].Update(gtx) {
			changed = true
		}
	}

	base := pr.Mode & (os.ModeSetuid | os.ModeSetgid | os.ModeSticky)

	if mode, ok := sshx.ParseMode(properties.octal.Text()); ok {
		base = mode &^ os.ModePerm
	}

	if changed {
		properties.lastOct = sshx.FormatMode(properties.mode(base))
		properties.octal.SetText(properties.lastOct)
		return
	}

	if text := properties.octal.Text(); text != properties.lastOct {
		properties.lastOct = text

		if mode, ok := sshx.ParseMode(text); ok {
			properties.setPerms(mode)
		}
	}
}

func (properties *properties) Layout(gtx Context) bool {
	pr, names, usage, sizing, loaded, err := properties.snapshot()

	if loaded && err == nil && !properties.filled {
		properties.fill(pr, names)
	}

	if properties.filled {
		properties.sync(gtx, pr)
	}

	if properties.ok.Clicked(gtx) && properties.filled && !properties.saving.Load() {
		properties.apply(pr, names)
	}

	closed := properties.close.Clicked(gtx) || properties.done.Load()
	ui := properties.app.Kit()
	th := ui.Th

	closed = ui.Dialog(gtx, &properties.dlg, kit.DialogOpts{
		Title:    properties.name,
		Subtitle: properties.full(),
		Width:    propsWidth,
		Body: func(gtx Context) Dimensions {
			if !loaded {
				return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted}, "Reading properties…")
			}

			if !properties.filled {
				return ui.Label(gtx, kit.TextStyle{Color: th.Danger, MaxLines: 4}, err.Error())
			}

			return properties.body(gtx, pr, usage, sizing, err)
		},
		Footer: kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &properties.close, kit.Ghost, nil, "Close") },
			func(gtx Context) Dimensions {
				label := "Apply"

				if properties.saving.Load() {
					label = "Applying…"
				}

				return ui.Button(gtx, &properties.ok, kit.Primary, nil, label)
			},
		),
	}) || closed

	if closed {
		properties.cancel()
	}

	return closed
}

func (properties *properties) body(gtx Context, pr sshx.Props, usage sshx.DirUsage, sizing bool, err error) Dimensions {
	ui := properties.app.Kit()
	th := ui.Th

	rows := []layout.FlexChild{
		properties.info(gtx, "Type", kind(pr)),
	}

	if pr.IsLink {
		rows = append(rows, properties.info(gtx, "Points to", pr.Target))
	}

	rows = append(rows,
		properties.info(gtx, "Size", sizeText(pr, usage, sizing)),
		properties.info(gtx, "Modified", stamp(pr.ModTime)),
	)

	if !pr.Accessed.IsZero() {
		rows = append(rows, properties.info(gtx, "Accessed", stamp(pr.Accessed)))
	}

	if err != nil {
		rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Danger, MaxLines: 3}, err.Error())
		}))
	}

	rows = append(rows,
		layout.Rigid(kit.Gap(14)),
		layout.Rigid(func(gtx Context) Dimensions { return properties.grid(gtx) }),
		layout.Rigid(kit.Gap(12)),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.LabeledField(gtx, "Octal", &properties.octal, kit.FieldOpts{Hint: "755", Mono: true})
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.LabeledField(gtx, "Owner", &properties.owner, kit.FieldOpts{Hint: "root"})
				}),
				layout.Rigid(kit.Gap(10)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.LabeledField(gtx, "Group", &properties.group, kit.FieldOpts{Hint: "root"})
				}),
			)
		}),
	)

	if pr.IsDir && !pr.IsLink {
		rows = append(rows,
			layout.Rigid(kit.Gap(12)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Checkbox(gtx, &properties.inside, "Apply to everything inside")
			}),
			layout.Rigid(kit.Gap(4)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 3}, "Folders get these permissions. Files get them without execute, unless they were already executable.")
			}),
		)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (properties *properties) info(gtx Context, label, value string) layout.FlexChild {
	ui := properties.app.Kit()
	th := ui.Th

	return layout.Rigid(func(gtx Context) Dimensions {
		return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(propsLabel)
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, label)
				}),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, MaxLines: 2}, value)
				}),
			)
		})
	})
}

func (properties *properties) grid(gtx Context) Dimensions {
	ui := properties.app.Kit()
	th := ui.Th
	cell := func(content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(permColumn)
			gtx.Constraints.Max.X = gtx.Dp(permColumn)
			return content(gtx)
		})
	}
	muted := kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}

	head := []layout.FlexChild{cell(func(gtx Context) Dimensions { return Dimensions{} })}

	for _, permRight := range permRights {
		head = append(head, cell(func(gtx Context) Dimensions { return ui.Label(gtx, muted, permRight) }))
	}

	rows := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, head...) }),
	}

	for ci, class := range permClasses {
		line := []layout.FlexChild{cell(func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall}, class) })}

		for ri := range permRights {
			toggle := &properties.perms[ci*3+ri]
			line = append(line, cell(func(gtx Context) Dimensions { return ui.Checkbox(gtx, toggle, "") }))
		}

		rows = append(rows, layout.Rigid(kit.Gap(8)), layout.Rigid(func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, line...)
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (properties *properties) apply(pr sshx.Props, names sshx.Names) {
	app := properties.app
	mode, ok := sshx.ParseMode(properties.octal.Text())

	if !ok {
		app.Toasts().Error("Invalid permissions", "Use three or four octal digits, like 755 or 2775.")
		return
	}

	uid, okU := names.UserID(properties.owner.Text())
	gid, okG := names.GroupID(properties.group.Text())

	if !okU || !okG {
		app.Toasts().Error("Unknown owner or group", "Use a name from the server or a numeric ID.")
		return
	}

	same := sshx.FormatMode(mode) == sshx.FormatMode(pr.Mode)
	chown := uid != pr.UID || gid != pr.GID
	inside := properties.inside.Value && pr.IsDir && !pr.IsLink

	if same && !chown && !inside {
		properties.done.Store(true)
		return
	}

	properties.saving.Store(true)

	go func() {
		err := properties.save(mode, uid, gid, chown, inside)
		properties.saving.Store(false)

		if err != nil {
			app.Toasts().Error("Couldn't change "+properties.name, err.Error())
			app.Invalidate()
			return
		}

		app.Toasts().Success("Properties saved", properties.name)
		properties.panel.load(app, properties.conn, properties.cwd)
		properties.done.Store(true)
		app.Invalidate()
	}()
}

func (properties *properties) save(mode os.FileMode, uid, gid uint32, chown, inside bool) error {
	files := properties.conn.sftp()

	if files == nil {
		return errNoConnection
	}

	if err := files.ChmodTree(properties.full(), mode, inside); err != nil {
		return err
	}

	if !chown {
		return nil
	}

	return files.ChownTree(properties.full(), uid, gid, inside)
}

func kind(pr sshx.Props) string {
	switch {
	case pr.IsLink && pr.IsDir:
		return "Link to a folder"
	case pr.IsLink:
		return "Link"
	case pr.IsDir:
		return "Folder"
	case pr.Mode.IsRegular():
		return "File"
	}

	return strings.TrimPrefix(pr.Mode.Type().String(), "-")
}

func sizeText(pr sshx.Props, dirUsage sshx.DirUsage, sizing bool) string {
	if !pr.IsDir || pr.IsLink {
		return format.Size(pr.Size)
	}

	text := fmt.Sprintf("%s in %d files and %d folders", format.Size(dirUsage.Size), dirUsage.Files, dirUsage.Folders)

	switch {
	case sizing:
		return "Counting… " + text
	case !dirUsage.Complete:
		return "More than " + text
	}

	return text
}

func stamp(moment time.Time) string {
	return moment.Local().Format("2 Jan 2006, 15:04:05")
}
