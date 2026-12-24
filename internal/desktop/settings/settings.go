package settings

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/effect"
	"github.com/northlighthq/windgate/internal/common/fonts"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
	"github.com/northlighthq/windgate/internal/platform/urlhandler"
)

var cursorStyles = []string{config.CursorBlock, config.CursorBar, config.CursorUnderline}

var clipboardModes = []string{config.ClipboardAsk, config.ClipboardAllow, config.ClipboardBlock}

var hostIconModes = []string{config.HostIconsOS, config.HostIconsTerminal}

var hostIconTints = []string{config.HostIconTintColor, config.HostIconTintMono}

var keymap = [][2]string{
	{"Search everywhere", "Ctrl+Shift+P"},
	{"New local terminal", "Ctrl+Shift+T"},
	{"New host", "Ctrl+Shift+N"},
	{"Close panel", "Ctrl+Shift+W"},
	{"Split right / down", "Ctrl+Shift+D / Ctrl+Shift+E"},
	{"Broadcast input to the tab", "Ctrl+Shift+B"},
	{"Move focus between panes", "Alt+Arrows"},
	{"Next / previous tab", "Ctrl+Tab / Ctrl+Shift+Tab"},
	{"Tool windows", "Alt+1 … Alt+6"},
	{"Copy / paste", "Ctrl+Shift+C / Ctrl+Shift+V"},
	{"Copy (with selection)", "Ctrl+C"},
	{"Find in terminal", "Ctrl+Shift+F"},
	{"Select all", "Ctrl+Shift+A"},
	{"Scroll history", "Shift+PgUp / Shift+PgDn"},
	{"Font size", "Ctrl+= / Ctrl+- / Ctrl+0"},
	{"Open link", "Ctrl+click"},
	{"Settings", "Ctrl+Alt+S · Ctrl+,"},
	{"Lock Windgate", "Ctrl+Shift+L"},
}

type Dialog struct {
	h       base.Host
	sec     security
	account accountPanel
	compact bool
	mcp     mcpSettings
	agent   string
	agentAt time.Time
	trig    triggers
	about   about
	s       config.Settings
	page    int
	swap    kit.Anim

	pages       []widget.Clickable
	theme       kit.Select
	cur         kit.Segmented
	clip        kit.Segmented
	shell       kit.Select
	termFont    kit.Select
	scheme      kit.Select
	density     kit.Segmented
	corners     kit.Segmented
	appIcon     kit.Segmented
	tabStyle    kit.Segmented
	accents     []widget.Clickable
	accent      string
	tabIcons    widget.Bool
	tabActivity widget.Bool
	hostIcon    kit.Segmented
	hostTint    kit.Segmented

	fontSize, lineHeight, scrollback, keepAlive         widget.Editor
	blink, copySel, confirm, hideIPs, restore, ligs, hl widget.Bool
	sftpOpen                                            widget.Bool
	uploadEffect                                        kit.Select
	effectStart                                         time.Time
	effectShown                                         int
	autoUpdate                                          widget.Bool
	links                                               widget.Bool
	linksJob                                            async
	skipTags                                            widget.Editor
	avatarSeed                                          string

	schemes schemeImport
	live    livePreview
	sliders map[*widget.Editor]*kit.Slider
	thumbs  []widget.Clickable

	pending         bool
	pendingSettings config.Settings
	pendingSince    time.Time
	editor          schemeEditor
	image           termImagePicker
	backdrop        kit.Segmented

	frameOpacity, termOpacity widget.Editor
	fontNames                 []string
	fontsScanned              bool

	list kit.ScrollList
}

func New(a base.Host) *Dialog {
	d := &Dialog{h: a, s: a.Settings(), pages: make([]widget.Clickable, len(settingsPages))}
	d.trig.load(a)
	dialogs.SingleLine(&d.fontSize, &d.lineHeight, &d.scrollback, &d.keepAlive, &d.skipTags, &d.frameOpacity, &d.termOpacity)
	d.frameOpacity.Filter = "0123456789"
	d.termOpacity.Filter = "0123456789"
	d.fontSize.Filter = "0123456789."
	d.lineHeight.Filter = "0123456789."
	d.scrollback.Filter = "0123456789"
	d.keepAlive.Filter = "0123456789"

	s := a.Settings()

	for i, n := range theme.Names {
		if n == s.Theme {
			d.theme.Value = i
		}
	}

	for i, m := range clipboardModes {
		if m == s.Clipboard {
			d.clip.Value = i
		}
	}

	for i, c := range cursorStyles {
		if c == s.CursorStyle {
			d.cur.Value = i
		}
	}

	for i, p := range a.Profiles() {
		if p.ID == s.Shell {
			d.shell.Value = i
		}
	}

	d.fontSize.SetText(strconv.FormatFloat(float64(s.FontSize), 'g', -1, 32))
	d.lineHeight.SetText(strconv.FormatFloat(float64(s.LineHeight), 'g', -1, 32))
	d.scrollback.SetText(strconv.Itoa(s.Scrollback))
	d.keepAlive.SetText(strconv.Itoa(s.KeepAlive))
	d.skipTags.SetText(s.BroadcastSkip)
	d.avatarSeed = s.AvatarSeed
	d.blink.Value = s.CursorBlink
	d.copySel.Value = s.CopyOnSelect
	d.confirm.Value = s.ConfirmClose
	d.sftpOpen.Value = s.SFTPOnConnect

	for i, style := range effect.Styles {
		if style.ID == s.UploadEffect {
			d.uploadEffect.Value = i
		}
	}

	d.hideIPs.Value = s.HideAddresses
	d.restore.Value = s.RestoreTabs
	d.ligs.Value = s.Ligatures
	d.hl.Value = s.Highlight
	d.tabIcons.Value = s.TabIcons
	d.tabActivity.Value = s.TabActivity
	d.accent = s.Accent
	d.accents = make([]widget.Clickable, len(theme.Accents))
	d.density.Value = index(theme.Densities, s.Density)
	d.corners.Value = index(theme.CornerStyles, s.Corners)
	d.appIcon.Value = index(appIconStyles, s.AppIcon)
	d.tabStyle.Value = index(tabStyles, s.TabStyle)
	d.backdrop.Value = max(0, index(backdropKinds, s.Backdrop))
	d.frameOpacity.SetText(strconv.Itoa(s.FrameOpacity))
	d.termOpacity.SetText(strconv.Itoa(s.TermOpacity))
	d.loadTermImage(s)
	d.hostIcon.Value = index(hostIconModes, s.HostIcons)
	d.hostTint.Value = index(hostIconTints, s.HostIconTint)
	d.scheme.Value = max(0, index(theme.Schemes(), s.TermScheme))
	d.autoUpdate.Value = s.AutoUpdate
	d.links.Value = urlhandler.Registered()

	d.listFonts(s.TerminalFont)

	if !d.fontsScanned {
		go func() {
			fonts.ScanInstalled()
			a.Invalidate()
		}()
	}

	d.sec.init(s.LockAfter)
	d.account.init()
	d.sec.readKnown.Value = s.SystemKnownHosts
	d.sec.writeKnown.Value = s.WriteKnownHosts
	d.sec.lockOnSystem.Value = s.LockOnSystemLock
	d.sec.hello.Value = s.WindowsHello
	d.sec.taskbarHosts.Value = s.TaskbarHosts
	d.list.Smooth = true
	d.page = pageAppearance
	return d
}

func (d *Dialog) listFonts(selected string) {
	d.fontsScanned = fonts.Scanned()
	d.fontNames = fontChoices(fonts.TerminalFamilies(), selected, d.fontsScanned)
	d.termFont.Value = max(0, index(d.fontNames, selected))
}

func fontChoices(families []string, selected string, scanned bool) []string {
	if scanned || selected == "" || slices.Contains(families, selected) {
		return families
	}

	return append(families, selected)
}

func (d *Dialog) collect(a base.Host) config.Settings {
	s, live := d.s, a.Settings()
	s.SFTPSort, s.SFTPReverse, s.SFTPHideHidden, s.SFTPFollow = live.SFTPSort, live.SFTPReverse, live.SFTPHideHidden, live.SFTPFollow
	s.Theme = theme.Names[d.theme.Value]
	s.CursorStyle = cursorStyles[d.cur.Value]
	s.Clipboard = clipboardModes[d.clip.Value]
	s.TerminalFont = d.fontNames[d.termFont.Value]

	if d.shell.Value < len(a.Profiles()) {
		s.Shell = a.Profiles()[d.shell.Value].ID
	}

	if v, err := strconv.ParseFloat(d.fontSize.Text(), 32); err == nil && v >= 8 && v <= 40 {
		s.FontSize = float32(v)
	}

	if v, err := strconv.ParseFloat(d.lineHeight.Text(), 32); err == nil && v >= 1 && v <= 2 {
		s.LineHeight = float32(v)
	}

	if v, err := strconv.Atoi(d.scrollback.Text()); err == nil && v >= 0 {
		s.Scrollback = v
	}

	if v, err := strconv.Atoi(d.keepAlive.Text()); err == nil && v >= 0 {
		s.KeepAlive = v
	}

	s.CursorBlink = d.blink.Value
	s.CopyOnSelect = d.copySel.Value
	s.ConfirmClose = d.confirm.Value
	s.SFTPOnConnect = d.sftpOpen.Value
	s.UploadEffect = effect.Styles[d.uploadEffect.Value].ID
	s.HideAddresses = d.hideIPs.Value
	s.RestoreTabs = d.restore.Value
	s.Ligatures = d.ligs.Value
	s.Highlight = d.hl.Value
	s.TabIcons = d.tabIcons.Value
	s.TabActivity = d.tabActivity.Value
	s.Accent = d.accent
	s.Density = theme.Densities[d.density.Value]
	s.Corners = theme.CornerStyles[d.corners.Value]
	s.AppIcon = appIconStyles[d.appIcon.Value]
	s.TabStyle = tabStyles[d.tabStyle.Value]
	s.Backdrop = backdropKinds[d.backdrop.Value]

	if v, err := strconv.Atoi(d.frameOpacity.Text()); err == nil {
		s.FrameOpacity = min(max(v, config.MinOpacity), config.MaxOpacity)
	}

	d.collectTermImage(&s)

	if v, err := strconv.Atoi(d.termOpacity.Text()); err == nil {
		s.TermOpacity = min(max(v, config.MinOpacity), config.MaxOpacity)
	}
	s.HostIcons = hostIconModes[d.hostIcon.Value]
	s.HostIconTint = hostIconTints[d.hostTint.Value]
	s.TermScheme = ""

	if d.scheme.Value > 0 {
		s.TermScheme = theme.Schemes()[d.scheme.Value]
	}
	s.AutoUpdate = d.autoUpdate.Value
	s.BroadcastSkip = strings.TrimSpace(d.skipTags.Text())
	s.AvatarSeed = d.avatarSeed
	s.LockAfter = lockAfterMinutes[d.sec.lockAfter.Value]
	s.SystemKnownHosts = d.sec.readKnown.Value
	s.WriteKnownHosts = d.sec.writeKnown.Value
	s.LockOnSystemLock = d.sec.lockOnSystem.Value
	s.WindowsHello = d.sec.hello.Value
	s.TaskbarHosts = d.sec.taskbarHosts.Value
	return s
}

func (d *Dialog) Flush() {
	d.pending = false
	d.commit(d.h)
}

func (d *Dialog) commit(a base.Host) {
	s := d.collect(a)
	triggersChanged := d.trig.changed()

	if s == d.s && !triggersChanged {
		return
	}

	if triggersChanged {
		list := d.trig.collect()

		if err := a.Vault().SetTriggers(list); err != nil {
			a.Toasts().Error("Couldn't save the triggers", err.Error())
			return
		}

		d.trig.saved = list
	}

	if s != d.s {
		a.UpdateSettings(s)
		d.s = s
	}
}

func (d *Dialog) handle(gtx C) {
	a := d.h
	d.sec.update(a, gtx)
	d.updateAccount(a, gtx)

	if d.page == pageMCP {
		d.mcp.update(a, gtx)
	}

	if d.page == pageAbout {
		d.about.update(a, gtx)
	}

	if err, ok := d.linksJob.poll(); ok {
		if err != nil {
			d.links.Value = !d.links.Value
			a.Toasts().Error("Couldn't change the link handler", err.Error())
		}
	}

	if d.links.Update(gtx) {
		if d.linksJob.busy() {
			d.links.Value = !d.links.Value
		} else {
			on := d.links.Value
			d.linksJob.run(a, func() error { return urlhandler.Set(on) })
		}
	}

	d.updateSchemes(a, gtx)
	d.updateEditor(a, gtx)
	d.updateTermImage(a, gtx)

	for i := range d.pages {
		if d.pages[i].Clicked(gtx) && i != d.page {
			d.SetPage(i)
		}
	}
}

func (d *Dialog) pageBody(gtx C) D {
	a := d.h
	k := a.Kit()

	d.compact = gtx.Constraints.Max.X < gtx.Dp(compactPageWidth)
	gap := unit.Dp(32)

	if d.compact {
		gap = compactNavGap
	}

	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return d.sidebar(a, gtx) }),
		layout.Rigid(kit.Gap(gap)),
		layout.Flexed(1, func(gtx C) D {
			shown := d.swap.Animate(gtx, 1, kit.Slow)

			if shown < 1 {
				defer paint.PushOpacity(gtx.Ops, shown).Pop()
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if d.page != pageAppearance {
						return D{}
					}

					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						page{k: k}.header(settingsPages[pageAppearance].title),
						layout.Rigid(func(gtx C) D { return d.livePreviewView(a, gtx) }),
					)
				}),
				layout.Flexed(1, func(gtx C) D {
					return k.List(gtx, &d.list, 1, func(gtx C, _ int) D { return d.content(a, gtx) })
				}),
			)
		}),
	)
}

func (d *Dialog) Page(gtx C) D {
	a := d.h

	if !d.fontsScanned && fonts.Scanned() {
		d.listFonts(d.fontNames[d.termFont.Value])
	}

	d.handle(gtx)
	d.applyWhenSettled(gtx)

	dims := layout.Inset{Top: pageInsetTop, Left: pageInsetSide, Right: pageInsetSide}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(pageMaxWidth))
		gtx.Constraints.Min = gtx.Constraints.Max
		return d.pageBody(gtx)
	})

	if d.mcp.confirming {
		d.mcp.confirm(a, gtx)
	}

	return dims
}

func (d *Dialog) applyWhenSettled(gtx C) {
	collected := d.collect(d.h)

	if collected == d.s && !d.trig.changed() {
		d.pending = false
		return
	}

	if !d.pending || collected != d.pendingSettings {
		d.pending, d.pendingSettings, d.pendingSince = true, collected, gtx.Now
	}

	wait := d.pendingSince.Add(applyDelay)

	if gtx.Now.Before(wait) {
		gtx.Execute(op.InvalidateCmd{At: wait})
		return
	}

	d.pending = false
	d.commit(d.h)
}

func vaultSummary(a base.Host) string {
	d := a.Vault().Snapshot()
	return fmt.Sprintf("%d hosts, %d keys, %d snippets.", len(d.Hosts), len(d.Keys), len(d.Snippets))
}

type (
	C = base.C
	D = base.D
)

func (d *Dialog) SetPage(i int) {
	d.page = i
	d.list.Position = layout.Position{}
	d.list.Smooth = true
	d.swap.Set(0)
}

var appIconStyles = []string{config.AppIconDark, config.AppIconLight}
