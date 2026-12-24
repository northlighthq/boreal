package onboarding

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/fonts"
	"github.com/northlighthq/windgate/internal/common/keys"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/mark"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/sshconfig"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/hosts"
)

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)

const (
	stepWelcome = iota
	stepLook
	stepTerminal
	stepSecurity
	stepHosts
	stepDone
	steps
)

const (
	minPassword  = vault.MinPassword
	columnWidth  = 560
	topMargin    = 48
	bottomMargin = 16
	bodyGutter   = 12
)

var cursorStyles = []string{config.CursorBlock, config.CursorBar, config.CursorUnderline}

var says = [steps]string{
	stepWelcome:  "Let's get Windgate ready. It only takes a minute.",
	stepLook:     "Pick a theme. The whole app changes right away, and you can switch later in Settings.",
	stepTerminal: keys.Label("The shell that opens with Ctrl+Shift+T, and how it looks."),
	stepSecurity: "Hosts and keys live in an encrypted vault. You can lock it with a password.",
	stepHosts:    "Bring in your servers.",
	stepDone:     "A few shortcuts worth knowing before you start.",
}

var titles = [steps]string{
	stepWelcome:  "Welcome to Windgate",
	stepLook:     "Pick your look",
	stepTerminal: "Your terminal",
	stepSecurity: "Lock your vault",
	stepHosts:    "Your servers",
	stepDone:     "You're all set",
}

var shortcuts = [][2]string{
	{"Search hosts, snippets and actions", "Ctrl+Shift+P"},
	{"New local terminal", "Ctrl+Shift+T"},
	{"New host", "Ctrl+Shift+N"},
	{"Split right / down", "Ctrl+Shift+D / E"},
	{"Tool panels", "Alt+1 … Alt+6"},
	{"Lock Windgate", "Ctrl+Shift+L"},
}

type Intro struct {
	app  base.Host
	step int

	stepAt  time.Time
	leaveAt time.Time
	blocker bool
	body    kit.ScrollList

	themes    []widget.Clickable
	iconDark  widget.Clickable
	iconLight widget.Clickable
	termFont  kit.Select
	shell     kit.Select
	cursor    kit.Segmented

	password, confirm widget.Editor
	osUnlock          widget.Bool
	passErr           string

	sshHosts   int
	importSSH  widget.Clickable
	addHost    widget.Clickable
	imported   bool
	openEditor bool

	back, next, skip widget.Clickable
}

func New(app base.Host) *Intro {
	settings := app.Settings()
	intro := &Intro{app: app, themes: make([]widget.Clickable, len(theme.Names))}
	intro.osUnlock.Value = true

	for _, editor := range []*widget.Editor{&intro.password, &intro.confirm} {
		editor.SingleLine, editor.Mask = true, '•'
	}

	for index, terminalFont := range fonts.TerminalFonts {
		if terminalFont == settings.TerminalFont {
			intro.termFont.Value = index
		}
	}

	for index, profile := range app.Profiles() {
		if profile.ID == settings.Shell {
			intro.shell.Value = index
		}
	}

	for index, cursorStyle := range cursorStyles {
		if cursorStyle == settings.CursorStyle {
			intro.cursor.Value = index
		}
	}

	if home, err := os.UserHomeDir(); err == nil {
		res, _ := sshconfig.Parse(filepath.Join(home, ".ssh", "config"))
		intro.sshHosts = len(res.Entries)
	}

	return intro
}

func (intro *Intro) apply(fn func(settings *config.Settings)) {
	settings := intro.app.Settings()
	fn(&settings)
	intro.app.UpdateSettings(settings)
}

func (intro *Intro) leave(now time.Time) {
	if !intro.leaveAt.IsZero() {
		return
	}

	intro.leaveAt = now
	intro.apply(func(settings *config.Settings) { settings.Onboarded = true })
}

func (intro *Intro) finish() bool {
	if intro.openEditor {
		intro.app.OpenDocked(base.Right, hosts.NewEditor(intro.app, hosts.Defaults()))
	}

	return true
}

func (intro *Intro) savePassword() bool {
	pass := intro.password.Text()
	keyless := !intro.app.Vault().OSUnlock()

	if pass == "" && !keyless {
		return true
	}

	switch {
	case keyless && len([]rune(pass)) < minPassword:
		intro.passErr = fmt.Sprintf("Windgate can't reach a system keyring here, so it needs a master password of at least %d characters.", minPassword)
		return false
	case len([]rune(pass)) < minPassword:
		intro.passErr = fmt.Sprintf("Use at least %d characters, or leave it empty to skip.", minPassword)
		return false
	case pass != intro.confirm.Text():
		intro.passErr = "The passwords don't match."
		return false
	}

	store := intro.app.Vault()

	if err := store.SetPassword("", pass); err != nil {
		intro.passErr = err.Error()
		return false
	}

	if !keyless && !intro.osUnlock.Value {
		store.SetOSUnlock(false)
	}

	intro.password.SetText("")
	intro.confirm.SetText("")
	return true
}

func (intro *Intro) goTo(step int, now time.Time) {
	if step == intro.step {
		return
	}

	intro.step, intro.stepAt, intro.passErr = step, now, ""
	intro.body.Position = layout.Position{}
}

func (intro *Intro) update(gtx Context) bool {
	now := gtx.Now
	settings := intro.app.Settings()

	for index := range intro.themes {
		if intro.themes[index].Clicked(gtx) && theme.Names[index] != settings.Theme {
			name := theme.Names[index]
			intro.apply(func(settings *config.Settings) { settings.Theme = name })
		}
	}

	if intro.iconDark.Clicked(gtx) {
		intro.apply(func(settings *config.Settings) { settings.AppIcon = config.AppIconDark })
	}

	if intro.iconLight.Clicked(gtx) {
		intro.apply(func(settings *config.Settings) { settings.AppIcon = config.AppIconLight })
	}

	if file := fonts.TerminalFonts[intro.termFont.Value]; file != settings.TerminalFont {
		intro.apply(func(settings *config.Settings) { settings.TerminalFont = file })
	}

	if ps := intro.app.Profiles(); intro.shell.Value < len(ps) && ps[intro.shell.Value].ID != settings.Shell {
		id := ps[intro.shell.Value].ID
		intro.apply(func(settings *config.Settings) { settings.Shell = id })
	}

	if command := cursorStyles[intro.cursor.Value]; command != settings.CursorStyle {
		intro.apply(func(settings *config.Settings) { settings.CursorStyle = command })
	}

	if intro.importSSH.Clicked(gtx) && !intro.imported {
		intro.imported = true
		intro.app.ImportSSHConfig()
	}

	if intro.addHost.Clicked(gtx) {
		intro.openEditor = true
		intro.goTo(stepDone, now)
	}

	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})

		if !ok {
			break
		}

		if keyEvent, ok := ev.(key.Event); ok && keyEvent.State == key.Press {
			intro.leave(now)
			return false
		}
	}

	if intro.skip.Clicked(gtx) {
		intro.leave(now)
		return false
	}

	if intro.back.Clicked(gtx) && intro.step > 0 {
		intro.goTo(intro.step-1, now)
	}

	if intro.next.Clicked(gtx) {
		switch {
		case intro.step == stepDone:
			intro.leave(now)
		case intro.step == stepSecurity && !intro.savePassword():
		default:
			intro.goTo(intro.step+1, now)
		}
	}

	return false
}

func (intro *Intro) Layout(gtx Context) bool {
	th := intro.app.Kit().Th
	size := gtx.Constraints.Max

	if intro.stepAt.IsZero() {
		intro.stepAt = gtx.Now
	}

	if !intro.leaveAt.IsZero() {
		return intro.farewell(gtx)
	}

	if intro.update(gtx) {
		return true
	}

	kit.Rect(gtx, image.Rectangle{Max: size}, th.Window)
	block := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &intro.blocker)
	block.Pop()

	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &intro.blocker, Kinds: pointer.Press | pointer.Release | pointer.Scroll}); !ok {
			break
		}
	}

	intro.content(gtx)
	intro.app.TitleBar(gtx)
	return false
}

func (intro *Intro) content(gtx Context) {
	ui := intro.app.Kit()
	th := ui.Th
	size := gtx.Constraints.Max
	width := min(gtx.Dp(columnWidth), size.X-gtx.Dp(48))

	rec := op.Record(gtx.Ops)
	nested := gtx
	nested.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, max(size.Y-gtx.Dp(topMargin+bottomMargin), 0))}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(nested,
		layout.Rigid(func(gtx Context) Dimensions { return mark.Layout(gtx, th.Name, 28) }),
		layout.Rigid(kit.Gap(28)),
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Weight: font.Medium}, fmt.Sprintf("Step %d of %d", intro.step+1, steps))
		}),
		layout.Rigid(kit.Gap(6)),
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeTitle, Weight: font.SemiBold}, titles[intro.step])
		}),
		layout.Rigid(kit.Gap(6)),
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 3}, says[intro.step])
		}),
		layout.Rigid(kit.Gap(24)),
		layout.Flexed(1, intro.scrollBody),
		layout.Rigid(kit.Gap(28)),
		layout.Rigid(intro.footer),
	)
	call := rec.Stop()

	x := (size.X - width) / 2
	y := max((size.Y-dims.Size.Y)/2, gtx.Dp(topMargin))

	eased := float32(ease(clamp01(gtx.Now.Sub(intro.stepAt).Seconds() / contentFade.Seconds())))
	y += int((1 - eased) * float32(gtx.Dp(12)))

	if eased < 1 {
		gtx.Execute(op.InvalidateCmd{})
		defer paint.PushOpacity(gtx.Ops, max(eased, 0.01)).Pop()
	}
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func (intro *Intro) scrollBody(gtx Context) Dimensions {
	gutter := gtx.Dp(bodyGutter)
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X += 2 * gutter

	defer op.Offset(image.Pt(-gutter, 0)).Push(gtx.Ops).Pop()
	dims := intro.app.Kit().List(gtx, &intro.body, 1, func(gtx Context, _ int) Dimensions {
		return layout.Inset{Left: bodyGutter, Right: bodyGutter}.Layout(gtx, intro.stepBody)
	})

	return Dimensions{Size: image.Pt(width, dims.Size.Y)}
}

func (intro *Intro) stepBody(gtx Context) Dimensions {
	switch intro.step {
	case stepLook:
		return intro.look(gtx)
	case stepTerminal:
		return intro.terminal(gtx)
	case stepSecurity:
		return intro.security(gtx)
	case stepHosts:
		return intro.servers(gtx)
	case stepDone:
		return intro.done(gtx)
	}

	return intro.welcome(gtx)
}

func (intro *Intro) footer(gtx Context) Dimensions {
	ui := intro.app.Kit()
	next := "Next"

	switch intro.step {
	case stepWelcome:
		next = "Let's go"
	case stepDone:
		next = "Start using Windgate"
	}

	children := []layout.FlexChild{
		layout.Rigid(intro.dots),
		layout.Flexed(1, func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)} }),
	}

	if intro.step < stepDone {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, &intro.skip, kit.Ghost, nil, "Skip intro") }), layout.Rigid(kit.Gap(8)))
	}

	if intro.step > stepWelcome {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, &intro.back, kit.Secondary, nil, "Back") }), layout.Rigid(kit.Gap(8)))
	}

	children = append(children, layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, &intro.next, kit.Primary, nil, next) }))
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

func (intro *Intro) dots(gtx Context) Dimensions {
	th := intro.app.Kit().Th
	children := make([]layout.FlexChild, 0, steps)

	for index := range steps {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			tint, width := kit.Fade(th.TextFaint, 0.5), gtx.Dp(6)

			switch {
			case index == intro.step:
				tint, width = th.Accent, gtx.Dp(18)
			case index < intro.step:
				tint = th.TextMuted
			}

			area := image.Rect(0, 0, width, gtx.Dp(6))
			kit.RRect(gtx, area, gtx.Dp(3), tint)
			return layout.Inset{Right: 6}.Layout(gtx, func(gtx Context) Dimensions { return Dimensions{Size: area.Max} })
		}))
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}
