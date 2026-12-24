package mobile

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/windgatesh/glyphs"
	"github.com/windgatesh/vt"

	"github.com/windgatesh/windgate/internal/common/fonts"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/termview"
	"github.com/windgatesh/windgate/internal/common/theme"
	"github.com/windgatesh/windgate/internal/common/toast"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/privacy"
	"github.com/windgatesh/windgate/internal/core/session"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/mobile/hosts"
	"github.com/windgatesh/windgate/internal/mobile/keys"
	"github.com/windgatesh/windgate/internal/mobile/lock"
	"github.com/windgatesh/windgate/internal/mobile/nav"
	"github.com/windgatesh/windgate/internal/mobile/settings"
	"github.com/windgatesh/windgate/internal/mobile/terminal"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const (
	appName      = "Windgate"
	phoneWidth   = 412
	phoneHeight  = 915
	transition   = 220 * time.Millisecond
	slideDp      = 28
	keyboardMin  = unit.Dp(120)
	maxJumpDepth = 4
	termCols     = 80
	termRows     = 24
	keepAlive    = 30 * time.Second
)

type App struct {
	win      *gioapp.Window
	kit      *kit.Kit
	glyphs   *glyphs.Set
	settings config.Settings
	vault    *vault.Vault
	toasts   toast.Stack
	data     vault.Data
	dataRev  uint64
	dataOK   bool

	stacks  [tabCount]*nav.Stack
	tab     tab
	tabBtns [tabCount]widget.Clickable
	back    widget.Clickable
	actions []ui.Action

	sheet    *ui.Sheet
	mu       sync.Mutex
	dialogs  []*ui.Dialog
	sessions []*terminal.Session
	lock     *lock.Screen
	setup    *lock.Setup
	locked   bool
	blur     bool
	shown    nav.Screen
	hostsRev uint64
	kept     int
	view     uintptr
	asked    bool
	focused  bool
	typing   bool
	full     bool
	hiddenAt time.Time
	now      time.Time
}

func sessionsText(count int) string {
	if count == 1 {
		return "1 SSH session open"
	}

	return strconv.Itoa(count) + " SSH sessions open"
}

func Run() error {
	store, recovered, err := openVault()

	if err != nil {
		return err
	}

	app := &App{win: new(gioapp.Window), settings: config.Load(), vault: store}

	if recovered {
		app.toasts.Info("Your old vault was set aside", "It was protected by this phone's secure storage and can't be opened here. Windgate started a new one.")
	}
	shaper, _ := fonts.LoadEmbedded()
	app.kit = kit.New(app.buildTheme(), shaper)
	app.glyphs, _ = fonts.Glyphs(app.settings.TerminalFont)
	app.lock = lock.New(app)
	app.setup = lock.NewSetup(app)
	app.toasts.OnChange(app.Invalidate)
	app.stacks = [tabCount]*nav.Stack{
		tabHosts:    nav.NewStack(hosts.NewList(app)),
		tabSessions: nav.NewStack(terminal.NewList(app)),
		tabKeys:     nav.NewStack(keys.NewList(app)),
		tabSettings: nav.NewStack(settings.NewRoot(app)),
	}

	app.win.Option(gioapp.Title(appName), gioapp.Size(unit.Dp(phoneWidth), unit.Dp(phoneHeight)))
	app.applyBars()
	return app.loop()
}

func (app *App) loop() error {
	var ops op.Ops

	for {
		switch value := app.win.Event().(type) {
		case gioapp.DestroyEvent:
			for _, entry := range app.sessions {
				entry.Sess.Close()
			}

			app.keepSessions(0)
			return value.Err
		case gioapp.ConfigEvent:
			switch {
			case value.Config.Focused && !app.focused:
				app.lockIfAway(time.Now())
				app.lock.Refocus()
				app.Invalidate()
			case !value.Config.Focused && app.focused:
				app.hiddenAt = time.Now().Round(0)
			}

			app.focused = value.Config.Focused
		case gioapp.FrameEvent:
			gtx := app.context(&ops, value)
			app.frame(gtx)
			value.Frame(gtx.Ops)
		default:
			app.platformEvent(value)
		}
	}
}

func (app *App) context(ops *op.Ops, frameEvent gioapp.FrameEvent) Context {
	ops.Reset()
	app.typing = frameEvent.Insets.Bottom > keyboardMin
	paint.Fill(ops, app.kit.Th.Panel)

	if app.full && frameEvent.Size.X > frameEvent.Size.Y {
		frameEvent.Insets.Top = 0
	}

	left, top := frameEvent.Metric.Dp(frameEvent.Insets.Left), frameEvent.Metric.Dp(frameEvent.Insets.Top)
	size := image.Pt(frameEvent.Size.X-left-frameEvent.Metric.Dp(frameEvent.Insets.Right), frameEvent.Size.Y-top-frameEvent.Metric.Dp(frameEvent.Insets.Bottom))
	op.Offset(image.Pt(left, top)).Add(ops)
	clip.Rect{Max: size}.Push(ops)

	return Context{Ops: ops, Now: frameEvent.Now, Source: frameEvent.Source, Metric: frameEvent.Metric, Constraints: layout.Exact(size)}
}

func (app *App) frame(gtx Context) {
	app.now = gtx.Now
	gtx.Constraints.Min = gtx.Constraints.Max
	app.kit.ReadPointer(gtx)
	app.kit.Redact = app.redactor()

	if app.vault.Locked() {
		app.forgetData()
		app.locked = true
		app.lock.Layout(gtx)
		app.toasts.Layout(gtx, app.kit, 0)
		return
	}

	if app.vault.NeedsPassword() {
		app.locked = true
		app.setup.Layout(gtx)
		app.toasts.Layout(gtx, app.kit, 0)
		return
	}

	if app.locked {
		app.locked, app.blur = false, true
	}

	if app.blur {
		app.blur = false
		gtx.Execute(key.FocusCmd{})
		gtx.Execute(key.SoftKeyboardCmd{Show: false})
	}

	app.handleBack(gtx)

	for index := range app.tabBtns {
		if app.tabBtns[index].Clicked(gtx) {
			app.selectTab(tab(index))
		}
	}

	if app.back.Clicked(gtx) {
		app.Pop()
	}

	app.prune()
	app.screen(gtx)
	app.overlays(gtx)
	app.kit.TrackPointer(gtx)
}

func (app *App) screen(gtx Context) {
	stack := app.stack()
	top := stack.Top()
	_, full := top.(ui.FullScreen)
	app.actions = nil

	if top != app.shown {
		app.shown = top
		app.refocus()
	}

	app.fillScreen(top)

	if ac, ok := top.(ui.Actionable); ok {
		app.actions = ac.Actions()
	}

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			if full {
				return Dimensions{}
			}

			return app.topBar(gtx)
		}),
		layout.Flexed(1, app.content),
		layout.Rigid(func(gtx Context) Dimensions {
			if stack.CanPop() || app.typing {
				return Dimensions{}
			}

			return app.bottomBar(gtx)
		}),
	)
}

func (app *App) fillScreen(top nav.Screen) {
	immersive, ok := top.(ui.Immersive)
	full := ok && immersive.Immersive()

	if full == app.full {
		return
	}

	app.full = full
	mode := gioapp.Windowed

	if full {
		mode = gioapp.Fullscreen
	}

	app.win.Option(mode.Option())
}

func (app *App) overlays(gtx Context) {
	app.toasts.Layout(gtx, app.kit, gtx.Dp(bottomBarHeight))

	if sheet := app.sheet; sheet != nil && sheet.Layout(gtx, app.kit) && app.sheet == sheet {
		app.sheet = nil
		app.refocus()
	}

	if dialog := app.dialog(); dialog != nil && dialog.Layout(gtx, app.kit) {
		app.mu.Lock()
		app.dialogs = slices.DeleteFunc(app.dialogs, func(value *ui.Dialog) bool { return value == dialog })
		app.mu.Unlock()
		app.refocus()
		app.Invalidate()
	}
}

func (app *App) content(gtx Context) Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	progress, back := app.stack().Transition(gtx.Now, transition)

	if progress < 1 {
		gtx.Execute(op.InvalidateCmd{})
		eased := 1 - (1-progress)*(1-progress)
		dir := float32(1)

		if back {
			dir = -1
		}

		dx := int(dir * (1 - eased) * float32(gtx.Dp(slideDp)))
		defer op.Offset(image.Pt(dx, 0)).Push(gtx.Ops).Pop()
		defer paint.PushOpacity(gtx.Ops, eased).Pop()
	}

	app.stack().Top().Layout(gtx)
	return Dimensions{Size: size}
}

func (app *App) handleBack(gtx Context) {
	if app.sheet == nil && app.dialog() == nil && !app.stack().CanPop() && app.tab == tabHosts {
		return
	}

	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameBack})

		if !ok {
			return
		}

		if keyEvent, ok := ev.(key.Event); ok && keyEvent.State == key.Press {
			app.goBack()
		}
	}
}

func (app *App) goBack() {
	switch {
	case app.dialog() != nil:
		app.dialog().Dismiss()
	case app.sheet != nil:
		app.sheet.Dismiss()
	case app.stack().CanPop():
		app.Pop()
	default:
		app.selectTab(tabHosts)
	}
}

func (app *App) refocus() {
	if app.sheet != nil || app.dialog() != nil {
		return
	}

	if focusable, ok := app.stack().Top().(ui.Focusable); ok {
		focusable.Refocus()
	}
}

func (app *App) stack() *nav.Stack {
	return app.stacks[app.tab]
}

func (app *App) selectTab(tab tab) {
	app.blur = true

	if tab == app.tab {
		app.stack().PopToRoot(time.Now())
		return
	}

	app.tab = tab
}

func (app *App) dialog() *ui.Dialog {
	app.mu.Lock()
	defer app.mu.Unlock()

	if len(app.dialogs) == 0 {
		return nil
	}

	return app.dialogs[0]
}

func (app *App) prune() {
	defer app.syncKeep()

	if rev := app.vault.Revision(); rev != app.hostsRev && !app.vault.Locked() {
		app.hostsRev = rev

		for _, entry := range slices.Clone(app.sessions) {
			host, ok := app.vault.Host(entry.Host.ID)

			if !ok {
				app.Close(entry)
				continue
			}

			entry.Host = host
		}
	}

	for _, entry := range app.sessions {
		select {
		case <-entry.Sess.Done():
			app.Close(entry)
			return
		default:
		}
	}
}

func (app *App) lockIfAway(now time.Time) {
	after := time.Duration(app.settings.LockAfter) * time.Minute

	if after <= 0 || app.hiddenAt.IsZero() || now.Sub(app.hiddenAt) < after {
		return
	}

	if !app.vault.HasPassword() || app.vault.Locked() {
		return
	}

	if err := app.vault.Lock(); err != nil {
		app.toasts.Info("Couldn't lock Windgate", ui.Sentence(err))
		return
	}

	app.sheet = nil
}

func (app *App) syncKeep() {
	if count := len(app.sessions); count != app.kept {
		app.kept = count
		app.keepSessions(count)
	}
}

func (app *App) Kit() *kit.Kit                 { return app.kit }
func (app *App) Vault() *vault.Vault           { return app.vault }
func (app *App) Settings() config.Settings     { return app.settings }
func (app *App) Invalidate()                   { app.win.Invalidate() }
func (app *App) Notify(title, message string)  { app.toasts.Info(title, message) }
func (app *App) Sessions() []*terminal.Session { return app.sessions }
func (app *App) ShowSheet(sheet *ui.Sheet)     { app.sheet = sheet; app.Invalidate() }

func (app *App) Ask(dialog *ui.Dialog) {
	app.mu.Lock()
	app.dialogs = append(app.dialogs, dialog)
	app.mu.Unlock()
	app.Invalidate()
}

func (app *App) UpdateSettings(preferences config.Settings) {
	old := app.settings
	app.settings = preferences
	config.Save(preferences)

	if preferences.Theme != old.Theme || preferences.Accent != old.Accent {
		app.kit.SetTheme(app.buildTheme())
		app.applyBars()
	}

	if preferences.TerminalFont != old.TerminalFont {
		if set, err := fonts.Glyphs(preferences.TerminalFont); err == nil {
			app.glyphs = set
		}
	}

	for _, entry := range app.sessions {
		entry.View.SetSettings(app.termSettings())
		entry.View.SetTheme(app.kit.Th)
		entry.View.SetFonts(app.glyphs)
	}

	app.Invalidate()
}

func (app *App) Connect(host vault.Host) {
	go app.vault.TouchHost(host.ID)

	var entry *terminal.Session
	sess := session.New(session.Options{
		Kind:       session.SSH,
		Target:     app.target(host, 0),
		Vault:      app.vault,
		Hooks:      app.hooks(),
		Redact:     func(text string) string { return app.redact(text) },
		KeepAlive:  keepAlive,
		Cols:       termCols,
		Rows:       termRows,
		Scrollback: app.settings.Scrollback,
		Title:      host.Title(),
		OnChange:   app.Invalidate,
		OnConnect: func(client *sshx.Client) {
			go app.detectOS(host.ID, client)
		},
		Refresh: func() (sshx.Target, string, bool) {
			fresh, ok := app.vault.Host(host.ID)

			if !ok || entry == nil {
				return sshx.Target{}, "", false
			}

			entry.Host = fresh
			return app.target(fresh, 0), fresh.Title(), true
		},
	})

	view := termview.New(sess, app.kit, app.glyphs, app.termSettings())
	view.OnPaste = func(text string) bool { return app.guardPaste(view, entry.Host.Title(), text) }
	entry = terminal.NewSession(sess, view, host)
	app.sessions = append(app.sessions, entry)
	app.Open(entry)
}

func (app *App) Open(entry *terminal.Session) {
	app.tab = tabSessions
	st := app.stack()
	st.PopToRoot(time.Now())
	st.Push(terminal.NewScreen(app, entry), time.Now())
	app.Invalidate()
}

func (app *App) Close(entry *terminal.Session) {
	index := slices.Index(app.sessions, entry)

	if index < 0 {
		return
	}

	app.sessions = slices.Delete(app.sessions, index, index+1)
	entry.Sess.Close()

	for _, st := range app.stacks {
		if sc, ok := st.Top().(*terminal.Screen); ok && sc.Session() == entry {
			st.Pop(time.Now())
		}
	}

	app.Invalidate()
}

func (app *App) target(host vault.Host, depth int) sshx.Target {
	target := sshx.Target{Host: host}

	if host.Auth == vault.AuthKey && host.KeyID != "" {
		if stored, ok := app.vault.Key(host.KeyID); ok {
			target.Key = &stored
		}
	}

	if host.JumpID != "" && host.JumpID != host.ID && depth < maxJumpDepth {
		if candidate, ok := app.vault.Host(host.JumpID); ok {
			jt := app.target(candidate, depth+1)
			target.Jump = &jt
		}
	}

	return target
}

func (app *App) detectOS(id string, client *sshx.Client) {
	if id == "" {
		return
	}

	if name, err := sshx.DetectOS(client); err == nil && name != "" && app.vault.SetHostOS(id, name) == nil {
		app.Invalidate()
	}
}

func (app *App) termSettings() termview.Settings {
	preferences := app.settings
	style := vt.CursorBlock

	switch preferences.CursorStyle {
	case config.CursorBar:
		style = vt.CursorBar
	case config.CursorUnderline:
		style = vt.CursorUnderline
	}

	return termview.Settings{
		TextSize:    unit.Sp(preferences.FontSize),
		LineHeight:  preferences.LineHeight,
		CursorStyle: style,
		CursorBlink: preferences.CursorBlink,
		Ligatures:   preferences.Ligatures,
		Highlight:   preferences.Highlight,
		Touch:       true,
	}
}

func (app *App) redactor() func(string) string {
	if !app.settings.HideAddresses {
		return nil
	}

	return privacy.RedactIPs
}

func (app *App) redact(text string) string {
	if redactor := app.redactor(); redactor != nil {
		return redactor(text)
	}

	return text
}

func (app *App) buildTheme() *theme.Theme {
	preferences := app.settings
	return theme.Build(preferences.Theme, theme.Options{Accent: preferences.Accent, Density: preferences.Density, Corners: preferences.Corners, Terminal: preferences.TermScheme})
}

func (app *App) applyBars() {
	th := app.kit.Th
	app.win.Option(gioapp.StatusColor(th.Panel), gioapp.NavigationColor(th.Panel))
}

func (app *App) Push(screen nav.Screen) {
	app.stack().Push(screen, time.Now())
	app.blur = true
	app.Invalidate()
}

func (app *App) Pop() {
	app.stack().Pop(time.Now())
	app.blur = true
	app.Invalidate()
}

const androidOS = "android"

func (app *App) Data() vault.Data {
	if rev := app.vault.Revision(); !app.dataOK || rev != app.dataRev {
		app.data, app.dataRev, app.dataOK = app.vault.Snapshot(), rev, true
	}

	return app.data
}

func (app *App) forgetData() {
	app.data, app.dataOK = vault.Data{}, false
}

func openVault() (*vault.Vault, bool, error) {
	store, err := vault.Open()

	if !errors.Is(err, vault.ErrNeedUnlock) || runtime.GOOS != androidOS {
		return store, false, err
	}

	dir, derr := config.Dir()

	if derr != nil {
		return nil, false, err
	}

	path := filepath.Join(dir, vault.FileName)

	if rerr := os.Rename(path, path+".unreadable-"+time.Now().Format("20060102-150405")); rerr != nil {
		return nil, false, err
	}

	store, err = vault.Open()
	return store, true, err
}
