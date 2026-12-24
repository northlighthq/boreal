package desktop

import (
	"fmt"
	"image"
	"net/url"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/x/explorer"
	"github.com/northlighthq/glyphs"

	"github.com/northlighthq/windgate/internal/common/fonts"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/common/toast"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/launch"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/transfer"
	"github.com/northlighthq/windgate/internal/core/tunnel"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
	"github.com/northlighthq/windgate/internal/desktop/hosts"
	"github.com/northlighthq/windgate/internal/desktop/onboarding"
	"github.com/northlighthq/windgate/internal/desktop/palette"
	"github.com/northlighthq/windgate/internal/desktop/settings"
	"github.com/northlighthq/windgate/internal/desktop/snippets"
	"github.com/northlighthq/windgate/internal/desktop/welcome"
	"github.com/northlighthq/windgate/internal/platform/backdrop"
	"github.com/northlighthq/windgate/internal/platform/open"
	"github.com/northlighthq/windgate/internal/platform/shell"
)

type (
	C = layout.Context
	D = layout.Dimensions
)

const (
	appName      = "Windgate"
	windowWidth  = 1280
	windowHeight = 800
	minWidth     = 640
	minHeight    = 420
	transferFile = "transfers.json"
	editsDir     = "edits"
)

type App struct {
	win         *gioapp.Window
	view        uintptr
	termImage   termImage
	settingsTab settingsTab
	explorer    *explorer.Explorer
	kit         *kit.Kit
	shaper      *text.Shaper
	face        font.Font
	glyphs      *glyphs.Set

	settings config.Settings
	vault    *vault.Vault
	profiles []shell.Profile

	ws         workspace
	tools      tools
	chrome     chrome
	welcome    *welcome.Screen
	palette    *palette.Palette
	toasts     toast.Stack
	bannerLift int
	tunnels    *tunnel.Manager
	transfers  *transfer.Queue

	modal       base.Modal
	leaving     base.Modal
	leaveAt     time.Time
	docked      [2]base.Modal
	prompts     promptQueue
	passes      passphrases
	lock        lockScreen
	dissolve    dissolve
	autoLock    autoLock
	taskbar     taskbar
	started     time.Time
	restored    bool
	drops       chan []string
	launches    chan launch.Request
	stopListen  func()
	dragOver    atomic.Bool
	extKeys     chan string
	snipKeys    snippetKeys
	frames      frameClock
	clips       chan serverClip
	allowedClip *serverClip

	maximized  bool
	fullscreen bool
	closing    bool
	hideAddrs  atomic.Bool
	autoUpdate atomic.Bool
	updates    updater
	keepAlive  atomic.Int64
	rate       trafficRate
	vaultRev   uint64
	mu         sync.Mutex

	protecting *dialogs.Form

	triggerSrc   []vault.Trigger
	triggers     []compiledTrigger
	triggerFired map[triggerKey]time.Time
	revealing    *Pane
}

func Run(args []string) error {
	v, err := vault.Open()

	if err != nil {
		return err
	}

	a := &App{
		win:      new(gioapp.Window),
		settings: config.Load(),
		vault:    v,
		profiles: shell.Detect(),
		drops:    make(chan []string, 8),
		extKeys:  make(chan string, 8),
		clips:    make(chan serverClip, 4),
		launches: make(chan launch.Request, 8),
	}
	a.syncLive()
	a.shaper, a.face = fonts.Load()
	a.glyphs, _ = fonts.Glyphs(a.settings.TerminalFont)
	settings.ReloadSchemes()
	a.kit = kit.New(a.buildTheme(), a.shaper)
	a.explorer = explorer.NewExplorer(a.win)
	a.tunnels = a.newTunnels()
	a.transfers = transfer.New(a.Invalidate)

	if dir, err := config.Dir(); err == nil {
		a.transfers.Persist(filepath.Join(dir, transferFile))
	}

	a.tools.init(a)

	if dir, err := config.Dir(); err == nil {
		a.tools.sftp.RestoreEdits(filepath.Join(dir, editsDir))
	}

	a.ws.onShow = a.hideSettings
	a.started = time.Now()
	a.welcome = welcome.New(a)
	a.palette = palette.New(a.kit, a.paletteEntries, a.paletteQuick, a.ws.focusActive)

	if !a.settings.Onboarded {
		a.Open(onboarding.New(a))
	}

	a.toasts.OnChange(a.Invalidate)
	a.loadTermImage()

	a.win.Option(
		gioapp.Title(appName),
		gioapp.Size(unit.Dp(windowWidth), unit.Dp(windowHeight)),
		gioapp.MinSize(unit.Dp(minWidth), unit.Dp(minHeight)),
		gioapp.Decorated(false),
	)

	a.startUpdates()
	a.startAutoLock()
	a.startTaskbar()
	a.startLaunches(args)
	return a.loop()
}

func (a *App) loop() error {
	for {
		ev := a.win.Event()
		a.explorer.ListenEvents(ev)

		switch e := ev.(type) {
		case gioapp.DestroyEvent:
			a.shutdown()
			a.applyUpdate()
			return e.Err
		case *gioapp.ClosingEvent:
			if a.confirmClose() {
				e.Abort()
			}
		case gioapp.ConfigEvent:
			a.maximized = e.Config.Mode == gioapp.Maximized
			a.fullscreen = e.Config.Mode == gioapp.Fullscreen
			a.configured()
		case gioapp.ViewEvent:
			a.attachView(e)
		case gioapp.FrameEvent:
			gtx := gioapp.NewContext(a.dissolve.begin(), e)
			scene := op.Record(gtx.Ops)
			locked := a.frame(gtx)
			a.dissolve.finish(gtx, scene.Stop(), locked)
			e.Frame(gtx.Ops)
		}
	}
}

func (a *App) confirmClose() bool {
	if a.closing || !a.settings.ConfirmClose || a.vault.Locked() {
		return false
	}

	ssh := 0

	for _, t := range a.ws.tabs {
		for _, p := range t.root.panes(nil) {
			if st, _ := p.sess.State(); p.sess.Kind == session.SSH && st == session.Connected {
				ssh++
			}
		}
	}

	tunnels := a.tunnels.Active()

	if ssh == 0 && tunnels == 0 {
		return false
	}

	msg := fmt.Sprintf("There are %d SSH sessions and %d active tunnels. All of them will be closed.", ssh, tunnels)
	a.Open(dialogs.NewConfirm(a.kit, "Quit Windgate?", msg, "Quit", func() {
		a.closing = true
		a.win.Perform(system.ActionClose)
	}))
	a.Invalidate()
	return true
}

func (a *App) shutdown() {
	if a.stopListen != nil {
		a.stopListen()
	}

	a.stopTaskbar()
	a.saveTabs()
	a.tools.sftp.Close()
	a.ws.closeAll()
	a.tunnels.StopAll()
	config.Save(a.settings)
}

func (a *App) Invalidate() {
	a.win.Invalidate()
}

func (a *App) th() *theme.Theme {
	return a.kit.Th
}

var Frames atomic.Int64

func (a *App) frame(gtx C) bool {
	Frames.Add(1)
	a.frames.begin(time.Now())
	a.syncTaskbar()

	if a.vault.Locked() {
		a.lockedFrame(gtx)
		return true
	}

	if a.dissolve.locked {
		a.unlocked()
	}

	select {
	case paths := <-a.drops:
		a.handleDrop(paths)
	case name := <-a.extKeys:
		if a.modal == nil {
			a.runSnippetKey(name)
		}
	default:
	}

	if _, intro := a.modal.(*onboarding.Intro); !intro && (a.modal == nil || a.modal == a.protecting) {
		if a.modal == nil {
			a.protecting = nil
		}

		a.requireProtection()
	}

	a.handleShortcuts(gtx)
	a.ws.reap(a)
	a.applyServerCopies(gtx)
	a.restoreTabs()
	a.handleLaunches()
	a.revealPending()

	if a.vault.Locked() {
		a.lockedFrame(gtx)
		return true
	}

	a.syncVault()

	gtx.Constraints.Min = gtx.Constraints.Max
	a.kit.ReadPointer(gtx)
	a.kit.Redact = a.redactor()
	a.bannerLift = 0

	if _, intro := a.modal.(*onboarding.Intro); !intro {
		a.chrome.shell(a, gtx)
		a.dropOverlay(gtx)
	}

	a.toasts.Layout(gtx, a.kit, a.bannerLift)

	a.palette.Layout(gtx)

	a.layoutModal(gtx)
	a.systemLock()
	a.idleLock(gtx)
	a.kit.TrackPointer(gtx)

	if a.vault.Revision() != a.vaultRev {
		gtx.Execute(op.InvalidateCmd{})
	}

	return false
}

func (a *App) lockedFrame(gtx C) {
	a.syncVault()
	a.ws.reap(a)
	gtx.Constraints.Min = gtx.Constraints.Max
	a.kit.ReadPointer(gtx)
	a.lockLayout(gtx)
	a.toasts.Layout(gtx, a.kit, 0)
	a.kit.TrackPointer(gtx)
}

func (a *App) syncVault() {
	rev := a.vault.Revision()

	if rev == a.vaultRev {
		return
	}

	a.vaultRev = rev
	a.tools.refresh(a)
	a.applyTriggers()
}

func (a *App) layoutModal(gtx C) {
	if a.modal == nil {
		if p := a.prompts.peek(); p != nil {
			a.modal = p
		}
	}

	if m := a.leaving; m != nil {
		if p := float32(gtx.Now.Sub(a.leaveAt)) / float32(dialogExit); p < 1 && m != a.modal {
			a.kit.Exit = max(1-p, 0.001)
			m.Layout(gtx.Disabled())
			a.kit.Exit = 0
			gtx.Execute(op.InvalidateCmd{})
		} else {
			a.leaving = nil
		}
	}

	if a.modal == nil {
		return
	}

	m := a.modal

	if !m.Layout(gtx) {
		return
	}

	a.leaving, a.leaveAt = m, gtx.Now

	if a.modal == m {
		a.modal = nil
		a.ws.focusActive()
	}
}

func (a *App) Open(m base.Modal) {
	a.palette.Close()
	a.modal = m
}

const dialogExit = 220 * time.Millisecond

var appShortcutKeys = []key.Name{"P", "T", "W", "D", "E", "N", "L", "B"}

var shortcuts = shortcutFilters()

func shortcutFilters() []event.Filter {
	var filters []event.Filter

	for _, mods := range keys.App {
		for _, name := range appShortcutKeys {
			filters = append(filters, key.Filter{Name: name, Required: mods})
		}
	}

	filters = append(filters,
		key.Filter{Name: key.NameTab, Required: key.ModCtrl, Optional: key.ModShift},
		key.Filter{Name: key.NamePageDown, Required: key.ModCtrl},
		key.Filter{Name: key.NamePageUp, Required: key.ModCtrl},
		key.Filter{Name: "1", Required: key.ModAlt},
		key.Filter{Name: "2", Required: key.ModAlt},
		key.Filter{Name: "3", Required: key.ModAlt},
		key.Filter{Name: "4", Required: key.ModAlt},
		key.Filter{Name: "5", Required: key.ModAlt},
		key.Filter{Name: "6", Required: key.ModAlt},
		key.Filter{Name: key.NameLeftArrow, Required: key.ModAlt},
		key.Filter{Name: key.NameRightArrow, Required: key.ModAlt},
		key.Filter{Name: key.NameUpArrow, Required: key.ModAlt},
		key.Filter{Name: key.NameDownArrow, Required: key.ModAlt},
		key.Filter{Name: ",", Required: key.ModCtrl},
		key.Filter{Name: "S", Required: key.ModCtrl | key.ModAlt},
	)

	if keys.Command != 0 {
		filters = append(filters, key.Filter{Name: ",", Required: keys.Command})
	}

	return filters
}

func (a *App) handleShortcuts(gtx C) {
	filters := a.snippetKeys().filters

	for {
		ev, ok := gtx.Event(filters...)

		if !ok {
			return
		}

		e, ok := ev.(key.Event)

		if !ok {
			continue
		}

		if e.State != key.Press || a.modal != nil {
			continue
		}

		if a.runSnippetKey(snippets.Binding{Name: e.Name, Mods: e.Modifiers}.String()) {
			continue
		}

		a.shortcut(e)
	}
}

func (a *App) shortcut(e key.Event) {
	shift := e.Modifiers.Contain(key.ModShift)

	switch e.Name {
	case "P":
		a.palette.Show()
	case "T":
		a.NewLocalTab(a.DefaultProfile())
	case "W":
		a.closeCurrent()
	case "D":
		a.ws.split(a, true)
	case "E":
		a.ws.split(a, false)
	case "N":
		a.OpenDocked(base.Right, hosts.NewEditor(a, vault.Host{}))
	case "L":
		a.LockVault()
	case "B":
		a.toggleActiveBroadcast()
	case key.NameTab:
		if shift {
			a.ws.cycle(-1)
		} else {
			a.ws.cycle(1)
		}
	case key.NamePageDown:
		a.ws.cycle(1)
	case key.NamePageUp:
		a.ws.cycle(-1)
	case "1", "2", "3", "4", "5", "6":
		a.tools.toggleIndex(a, int(e.Name[0]-'1'))
	case key.NameLeftArrow:
		a.ws.moveFocus(-1, 0)
	case key.NameRightArrow:
		a.ws.moveFocus(1, 0)
	case key.NameUpArrow:
		a.ws.moveFocus(0, -1)
	case key.NameDownArrow:
		a.ws.moveFocus(0, 1)
	case ",", "S":
		a.OpenSettings()
	}
}

func (a *App) SetTheme(name string) {
	a.settings.Theme = name
	a.kit.SetTheme(a.buildTheme())
	a.ws.applyTheme(a)
	config.Save(a.settings)
}

func (a *App) buildTheme() *theme.Theme {
	return a.PreviewTheme(a.settings)
}

func (a *App) PreviewTheme(s config.Settings) *theme.Theme {
	built := theme.Build(s.Theme, theme.Options{Accent: s.Accent, Density: s.Density, Corners: s.Corners, Terminal: s.TermScheme})

	if s.Backdrop != config.BackdropNone && backdrop.Supported() {
		built.Translucent(percent(s.FrameOpacity), percent(s.TermOpacity))
	}

	if s.TermImage != "" {
		built.TerminalVeil(percent(s.TermImageDim))
	}

	return built
}

func (a *App) applyBackdrop() {
	view, kind := a.view, a.settings.Backdrop

	if view == 0 || !backdrop.Supported() {
		return
	}

	go a.win.Run(func() { backdrop.Apply(view, kind) })
}

func percent(value int) float32 {
	return float32(min(max(value, config.MinOpacity), config.MaxOpacity)) / config.MaxOpacity
}

func (a *App) applySettings() {
	a.loadTermImage()

	if g, err := fonts.Glyphs(a.settings.TerminalFont); err == nil {
		a.glyphs = g
	}

	a.ws.applySettings(a)
	config.Save(a.settings)
}

func openURL(raw string) bool {
	u, err := url.Parse(raw)

	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}

	return open.URL(u.String()) == nil
}

func moveArea(gtx C, size image.Point) {
	defer clipRect(gtx, size).Pop()
	system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
}
