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
	C = base.C
	D = base.D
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
	h    base.Host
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

func New(h base.Host) *Intro {
	s := h.Settings()
	d := &Intro{h: h, themes: make([]widget.Clickable, len(theme.Names))}
	d.osUnlock.Value = true

	for _, e := range []*widget.Editor{&d.password, &d.confirm} {
		e.SingleLine, e.Mask = true, '•'
	}

	for i, f := range fonts.TerminalFonts {
		if f == s.TerminalFont {
			d.termFont.Value = i
		}
	}

	for i, p := range h.Profiles() {
		if p.ID == s.Shell {
			d.shell.Value = i
		}
	}

	for i, c := range cursorStyles {
		if c == s.CursorStyle {
			d.cursor.Value = i
		}
	}

	if home, err := os.UserHomeDir(); err == nil {
		res, _ := sshconfig.Parse(filepath.Join(home, ".ssh", "config"))
		d.sshHosts = len(res.Entries)
	}

	return d
}

func (d *Intro) apply(fn func(s *config.Settings)) {
	s := d.h.Settings()
	fn(&s)
	d.h.UpdateSettings(s)
}

func (d *Intro) leave(now time.Time) {
	if !d.leaveAt.IsZero() {
		return
	}

	d.leaveAt = now
	d.apply(func(s *config.Settings) { s.Onboarded = true })
}

func (d *Intro) finish() bool {
	if d.openEditor {
		d.h.OpenDocked(base.Right, hosts.NewEditor(d.h, hosts.Defaults()))
	}

	return true
}

func (d *Intro) savePassword() bool {
	pass := d.password.Text()
	keyless := !d.h.Vault().OSUnlock()

	if pass == "" && !keyless {
		return true
	}

	switch {
	case keyless && len([]rune(pass)) < minPassword:
		d.passErr = fmt.Sprintf("Windgate can't reach a system keyring here, so it needs a master password of at least %d characters.", minPassword)
		return false
	case len([]rune(pass)) < minPassword:
		d.passErr = fmt.Sprintf("Use at least %d characters, or leave it empty to skip.", minPassword)
		return false
	case pass != d.confirm.Text():
		d.passErr = "The passwords don't match."
		return false
	}

	v := d.h.Vault()

	if err := v.SetPassword("", pass); err != nil {
		d.passErr = err.Error()
		return false
	}

	if !keyless && !d.osUnlock.Value {
		v.SetOSUnlock(false)
	}

	d.password.SetText("")
	d.confirm.SetText("")
	return true
}

func (d *Intro) goTo(step int, now time.Time) {
	if step == d.step {
		return
	}

	d.step, d.stepAt, d.passErr = step, now, ""
	d.body.Position = layout.Position{}
}

func (d *Intro) update(gtx C) bool {
	now := gtx.Now
	s := d.h.Settings()

	for i := range d.themes {
		if d.themes[i].Clicked(gtx) && theme.Names[i] != s.Theme {
			name := theme.Names[i]
			d.apply(func(s *config.Settings) { s.Theme = name })
		}
	}

	if d.iconDark.Clicked(gtx) {
		d.apply(func(s *config.Settings) { s.AppIcon = config.AppIconDark })
	}

	if d.iconLight.Clicked(gtx) {
		d.apply(func(s *config.Settings) { s.AppIcon = config.AppIconLight })
	}

	if f := fonts.TerminalFonts[d.termFont.Value]; f != s.TerminalFont {
		d.apply(func(s *config.Settings) { s.TerminalFont = f })
	}

	if ps := d.h.Profiles(); d.shell.Value < len(ps) && ps[d.shell.Value].ID != s.Shell {
		id := ps[d.shell.Value].ID
		d.apply(func(s *config.Settings) { s.Shell = id })
	}

	if c := cursorStyles[d.cursor.Value]; c != s.CursorStyle {
		d.apply(func(s *config.Settings) { s.CursorStyle = c })
	}

	if d.importSSH.Clicked(gtx) && !d.imported {
		d.imported = true
		d.h.ImportSSHConfig()
	}

	if d.addHost.Clicked(gtx) {
		d.openEditor = true
		d.goTo(stepDone, now)
	}

	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})

		if !ok {
			break
		}

		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			d.leave(now)
			return false
		}
	}

	if d.skip.Clicked(gtx) {
		d.leave(now)
		return false
	}

	if d.back.Clicked(gtx) && d.step > 0 {
		d.goTo(d.step-1, now)
	}

	if d.next.Clicked(gtx) {
		switch {
		case d.step == stepDone:
			d.leave(now)
		case d.step == stepSecurity && !d.savePassword():
		default:
			d.goTo(d.step+1, now)
		}
	}

	return false
}

func (d *Intro) Layout(gtx C) bool {
	th := d.h.Kit().Th
	size := gtx.Constraints.Max

	if d.stepAt.IsZero() {
		d.stepAt = gtx.Now
	}

	if !d.leaveAt.IsZero() {
		return d.farewell(gtx)
	}

	if d.update(gtx) {
		return true
	}

	kit.Rect(gtx, image.Rectangle{Max: size}, th.Window)
	block := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &d.blocker)
	block.Pop()

	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &d.blocker, Kinds: pointer.Press | pointer.Release | pointer.Scroll}); !ok {
			break
		}
	}

	d.content(gtx)
	d.h.TitleBar(gtx)
	return false
}

func (d *Intro) content(gtx C) {
	k := d.h.Kit()
	th := k.Th
	size := gtx.Constraints.Max
	width := min(gtx.Dp(columnWidth), size.X-gtx.Dp(48))

	rec := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, max(size.Y-gtx.Dp(topMargin+bottomMargin), 0))}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(g,
		layout.Rigid(func(gtx C) D { return mark.Layout(gtx, th.Name, 28) }),
		layout.Rigid(kit.Gap(28)),
		layout.Rigid(func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Weight: font.Medium}, fmt.Sprintf("Step %d of %d", d.step+1, steps))
		}),
		layout.Rigid(kit.Gap(6)),
		layout.Rigid(func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Size: th.TextSizeTitle, Weight: font.SemiBold}, titles[d.step])
		}),
		layout.Rigid(kit.Gap(6)),
		layout.Rigid(func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 3}, says[d.step])
		}),
		layout.Rigid(kit.Gap(24)),
		layout.Flexed(1, d.scrollBody),
		layout.Rigid(kit.Gap(28)),
		layout.Rigid(d.footer),
	)
	call := rec.Stop()

	x := (size.X - width) / 2
	y := max((size.Y-dims.Size.Y)/2, gtx.Dp(topMargin))

	e := float32(ease(clamp01(gtx.Now.Sub(d.stepAt).Seconds() / contentFade.Seconds())))
	y += int((1 - e) * float32(gtx.Dp(12)))

	if e < 1 {
		gtx.Execute(op.InvalidateCmd{})
		defer paint.PushOpacity(gtx.Ops, max(e, 0.01)).Pop()
	}
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func (d *Intro) scrollBody(gtx C) D {
	gutter := gtx.Dp(bodyGutter)
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X += 2 * gutter

	defer op.Offset(image.Pt(-gutter, 0)).Push(gtx.Ops).Pop()
	dims := d.h.Kit().List(gtx, &d.body, 1, func(gtx C, _ int) D {
		return layout.Inset{Left: bodyGutter, Right: bodyGutter}.Layout(gtx, d.stepBody)
	})

	return D{Size: image.Pt(width, dims.Size.Y)}
}

func (d *Intro) stepBody(gtx C) D {
	switch d.step {
	case stepLook:
		return d.look(gtx)
	case stepTerminal:
		return d.terminal(gtx)
	case stepSecurity:
		return d.security(gtx)
	case stepHosts:
		return d.servers(gtx)
	case stepDone:
		return d.done(gtx)
	}

	return d.welcome(gtx)
}

func (d *Intro) footer(gtx C) D {
	k := d.h.Kit()
	next := "Next"

	switch d.step {
	case stepWelcome:
		next = "Let's go"
	case stepDone:
		next = "Start using Windgate"
	}

	children := []layout.FlexChild{
		layout.Rigid(d.dots),
		layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, 0)} }),
	}

	if d.step < stepDone {
		children = append(children, layout.Rigid(func(gtx C) D { return k.Button(gtx, &d.skip, kit.Ghost, nil, "Skip intro") }), layout.Rigid(kit.Gap(8)))
	}

	if d.step > stepWelcome {
		children = append(children, layout.Rigid(func(gtx C) D { return k.Button(gtx, &d.back, kit.Secondary, nil, "Back") }), layout.Rigid(kit.Gap(8)))
	}

	children = append(children, layout.Rigid(func(gtx C) D { return k.Button(gtx, &d.next, kit.Primary, nil, next) }))
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

func (d *Intro) dots(gtx C) D {
	th := d.h.Kit().Th
	children := make([]layout.FlexChild, 0, steps)

	for i := range steps {
		children = append(children, layout.Rigid(func(gtx C) D {
			c, w := kit.Fade(th.TextFaint, 0.5), gtx.Dp(6)

			switch {
			case i == d.step:
				c, w = th.Accent, gtx.Dp(18)
			case i < d.step:
				c = th.TextMuted
			}

			r := image.Rect(0, 0, w, gtx.Dp(6))
			kit.RRect(gtx, r, gtx.Dp(3), c)
			return layout.Inset{Right: 6}.Layout(gtx, func(gtx C) D { return D{Size: r.Max} })
		}))
	}

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}
