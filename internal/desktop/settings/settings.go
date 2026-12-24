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
	app     base.Host
	sec     security
	account accountPanel
	compact bool
	mcp     mcpSettings
	agent   string
	agentAt time.Time
	trig    triggers
	about   about
	saved   config.Settings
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

func New(app base.Host) *Dialog {
	dialog := &Dialog{app: app, saved: app.Settings(), pages: make([]widget.Clickable, len(settingsPages))}
	dialog.trig.load(app)
	dialogs.SingleLine(&dialog.fontSize, &dialog.lineHeight, &dialog.scrollback, &dialog.keepAlive, &dialog.skipTags, &dialog.frameOpacity, &dialog.termOpacity)
	dialog.frameOpacity.Filter = "0123456789"
	dialog.termOpacity.Filter = "0123456789"
	dialog.fontSize.Filter = "0123456789."
	dialog.lineHeight.Filter = "0123456789."
	dialog.scrollback.Filter = "0123456789"
	dialog.keepAlive.Filter = "0123456789"

	settings := app.Settings()

	for index, name := range theme.Names {
		if name == settings.Theme {
			dialog.theme.Value = index
		}
	}

	for index, clipboardMode := range clipboardModes {
		if clipboardMode == settings.Clipboard {
			dialog.clip.Value = index
		}
	}

	for index, cursorStyle := range cursorStyles {
		if cursorStyle == settings.CursorStyle {
			dialog.cur.Value = index
		}
	}

	for index, profile := range app.Profiles() {
		if profile.ID == settings.Shell {
			dialog.shell.Value = index
		}
	}

	dialog.fontSize.SetText(strconv.FormatFloat(float64(settings.FontSize), 'g', -1, 32))
	dialog.lineHeight.SetText(strconv.FormatFloat(float64(settings.LineHeight), 'g', -1, 32))
	dialog.scrollback.SetText(strconv.Itoa(settings.Scrollback))
	dialog.keepAlive.SetText(strconv.Itoa(settings.KeepAlive))
	dialog.skipTags.SetText(settings.BroadcastSkip)
	dialog.avatarSeed = settings.AvatarSeed
	dialog.blink.Value = settings.CursorBlink
	dialog.copySel.Value = settings.CopyOnSelect
	dialog.confirm.Value = settings.ConfirmClose
	dialog.sftpOpen.Value = settings.SFTPOnConnect

	for index, style := range effect.Styles {
		if style.ID == settings.UploadEffect {
			dialog.uploadEffect.Value = index
		}
	}

	dialog.hideIPs.Value = settings.HideAddresses
	dialog.restore.Value = settings.RestoreTabs
	dialog.ligs.Value = settings.Ligatures
	dialog.hl.Value = settings.Highlight
	dialog.tabIcons.Value = settings.TabIcons
	dialog.tabActivity.Value = settings.TabActivity
	dialog.accent = settings.Accent
	dialog.accents = make([]widget.Clickable, len(theme.Accents))
	dialog.density.Value = index(theme.Densities, settings.Density)
	dialog.corners.Value = index(theme.CornerStyles, settings.Corners)
	dialog.appIcon.Value = index(appIconStyles, settings.AppIcon)
	dialog.tabStyle.Value = index(tabStyles, settings.TabStyle)
	dialog.backdrop.Value = max(0, index(backdropKinds, settings.Backdrop))
	dialog.frameOpacity.SetText(strconv.Itoa(settings.FrameOpacity))
	dialog.termOpacity.SetText(strconv.Itoa(settings.TermOpacity))
	dialog.loadTermImage(settings)
	dialog.hostIcon.Value = index(hostIconModes, settings.HostIcons)
	dialog.hostTint.Value = index(hostIconTints, settings.HostIconTint)
	dialog.scheme.Value = max(0, index(theme.Schemes(), settings.TermScheme))
	dialog.autoUpdate.Value = settings.AutoUpdate
	dialog.links.Value = urlhandler.Registered()

	dialog.listFonts(settings.TerminalFont)

	if !dialog.fontsScanned {
		go func() {
			fonts.ScanInstalled()
			app.Invalidate()
		}()
	}

	dialog.sec.init(settings.LockAfter)
	dialog.account.init()
	dialog.sec.readKnown.Value = settings.SystemKnownHosts
	dialog.sec.writeKnown.Value = settings.WriteKnownHosts
	dialog.sec.lockOnSystem.Value = settings.LockOnSystemLock
	dialog.sec.hello.Value = settings.WindowsHello
	dialog.sec.taskbarHosts.Value = settings.TaskbarHosts
	dialog.list.Smooth = true
	dialog.page = pageAppearance
	return dialog
}

func (dialog *Dialog) listFonts(selected string) {
	dialog.fontsScanned = fonts.Scanned()
	dialog.fontNames = fontChoices(fonts.TerminalFamilies(), selected, dialog.fontsScanned)
	dialog.termFont.Value = max(0, index(dialog.fontNames, selected))
}

func fontChoices(families []string, selected string, scanned bool) []string {
	if scanned || selected == "" || slices.Contains(families, selected) {
		return families
	}

	return append(families, selected)
}

func (dialog *Dialog) collect(app base.Host) config.Settings {
	settings, live := dialog.saved, app.Settings()
	settings.SFTPSort, settings.SFTPReverse, settings.SFTPHideHidden, settings.SFTPFollow = live.SFTPSort, live.SFTPReverse, live.SFTPHideHidden, live.SFTPFollow
	settings.Theme = theme.Names[dialog.theme.Value]
	settings.CursorStyle = cursorStyles[dialog.cur.Value]
	settings.Clipboard = clipboardModes[dialog.clip.Value]
	settings.TerminalFont = dialog.fontNames[dialog.termFont.Value]

	if dialog.shell.Value < len(app.Profiles()) {
		settings.Shell = app.Profiles()[dialog.shell.Value].ID
	}

	if number, err := strconv.ParseFloat(dialog.fontSize.Text(), 32); err == nil && number >= 8 && number <= 40 {
		settings.FontSize = float32(number)
	}

	if number, err := strconv.ParseFloat(dialog.lineHeight.Text(), 32); err == nil && number >= 1 && number <= 2 {
		settings.LineHeight = float32(number)
	}

	if number, err := strconv.Atoi(dialog.scrollback.Text()); err == nil && number >= 0 {
		settings.Scrollback = number
	}

	if number, err := strconv.Atoi(dialog.keepAlive.Text()); err == nil && number >= 0 {
		settings.KeepAlive = number
	}

	settings.CursorBlink = dialog.blink.Value
	settings.CopyOnSelect = dialog.copySel.Value
	settings.ConfirmClose = dialog.confirm.Value
	settings.SFTPOnConnect = dialog.sftpOpen.Value
	settings.UploadEffect = effect.Styles[dialog.uploadEffect.Value].ID
	settings.HideAddresses = dialog.hideIPs.Value
	settings.RestoreTabs = dialog.restore.Value
	settings.Ligatures = dialog.ligs.Value
	settings.Highlight = dialog.hl.Value
	settings.TabIcons = dialog.tabIcons.Value
	settings.TabActivity = dialog.tabActivity.Value
	settings.Accent = dialog.accent
	settings.Density = theme.Densities[dialog.density.Value]
	settings.Corners = theme.CornerStyles[dialog.corners.Value]
	settings.AppIcon = appIconStyles[dialog.appIcon.Value]
	settings.TabStyle = tabStyles[dialog.tabStyle.Value]
	settings.Backdrop = backdropKinds[dialog.backdrop.Value]

	if number, err := strconv.Atoi(dialog.frameOpacity.Text()); err == nil {
		settings.FrameOpacity = min(max(number, config.MinOpacity), config.MaxOpacity)
	}

	dialog.collectTermImage(&settings)

	if number, err := strconv.Atoi(dialog.termOpacity.Text()); err == nil {
		settings.TermOpacity = min(max(number, config.MinOpacity), config.MaxOpacity)
	}
	settings.HostIcons = hostIconModes[dialog.hostIcon.Value]
	settings.HostIconTint = hostIconTints[dialog.hostTint.Value]
	settings.TermScheme = ""

	if dialog.scheme.Value > 0 {
		settings.TermScheme = theme.Schemes()[dialog.scheme.Value]
	}
	settings.AutoUpdate = dialog.autoUpdate.Value
	settings.BroadcastSkip = strings.TrimSpace(dialog.skipTags.Text())
	settings.AvatarSeed = dialog.avatarSeed
	settings.LockAfter = lockAfterMinutes[dialog.sec.lockAfter.Value]
	settings.SystemKnownHosts = dialog.sec.readKnown.Value
	settings.WriteKnownHosts = dialog.sec.writeKnown.Value
	settings.LockOnSystemLock = dialog.sec.lockOnSystem.Value
	settings.WindowsHello = dialog.sec.hello.Value
	settings.TaskbarHosts = dialog.sec.taskbarHosts.Value
	return settings
}

func (dialog *Dialog) Flush() {
	dialog.pending = false
	dialog.commit(dialog.app)
}

func (dialog *Dialog) commit(app base.Host) {
	settings := dialog.collect(app)
	triggersChanged := dialog.trig.changed()

	if settings == dialog.saved && !triggersChanged {
		return
	}

	if triggersChanged {
		list := dialog.trig.collect()

		if err := app.Vault().SetTriggers(list); err != nil {
			app.Toasts().Error("Couldn't save the triggers", err.Error())
			return
		}

		dialog.trig.saved = list
	}

	if settings != dialog.saved {
		app.UpdateSettings(settings)
		dialog.saved = settings
	}
}

func (dialog *Dialog) handle(gtx Context) {
	app := dialog.app
	dialog.sec.update(app, gtx)
	dialog.updateAccount(app, gtx)

	if dialog.page == pageMCP {
		dialog.mcp.update(app, gtx)
	}

	if dialog.page == pageAbout {
		dialog.about.update(app, gtx)
	}

	if err, ok := dialog.linksJob.poll(); ok {
		if err != nil {
			dialog.links.Value = !dialog.links.Value
			app.Toasts().Error("Couldn't change the link handler", err.Error())
		}
	}

	if dialog.links.Update(gtx) {
		if dialog.linksJob.busy() {
			dialog.links.Value = !dialog.links.Value
		} else {
			on := dialog.links.Value
			dialog.linksJob.run(app, func() error { return urlhandler.Set(on) })
		}
	}

	dialog.updateSchemes(app, gtx)
	dialog.updateEditor(app, gtx)
	dialog.updateTermImage(app, gtx)

	for index := range dialog.pages {
		if dialog.pages[index].Clicked(gtx) && index != dialog.page {
			dialog.SetPage(index)
		}
	}
}

func (dialog *Dialog) pageBody(gtx Context) Dimensions {
	app := dialog.app
	ui := app.Kit()

	dialog.compact = gtx.Constraints.Max.X < gtx.Dp(compactPageWidth)
	gap := unit.Dp(32)

	if dialog.compact {
		gap = compactNavGap
	}

	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions { return dialog.sidebar(app, gtx) }),
		layout.Rigid(kit.Gap(gap)),
		layout.Flexed(1, func(gtx Context) Dimensions {
			shown := dialog.swap.Animate(gtx, 1, kit.Slow)

			if shown < 1 {
				defer paint.PushOpacity(gtx.Ops, shown).Pop()
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					if dialog.page != pageAppearance {
						return Dimensions{}
					}

					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						page{ui: ui}.header(settingsPages[pageAppearance].title),
						layout.Rigid(func(gtx Context) Dimensions { return dialog.livePreviewView(app, gtx) }),
					)
				}),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.List(gtx, &dialog.list, 1, func(gtx Context, _ int) Dimensions { return dialog.content(app, gtx) })
				}),
			)
		}),
	)
}

func (dialog *Dialog) Page(gtx Context) Dimensions {
	app := dialog.app

	if !dialog.fontsScanned && fonts.Scanned() {
		dialog.listFonts(dialog.fontNames[dialog.termFont.Value])
	}

	dialog.handle(gtx)
	dialog.applyWhenSettled(gtx)

	dims := layout.Inset{Top: pageInsetTop, Left: pageInsetSide, Right: pageInsetSide}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(pageMaxWidth))
		gtx.Constraints.Min = gtx.Constraints.Max
		return dialog.pageBody(gtx)
	})

	if dialog.mcp.confirming {
		dialog.mcp.confirm(app, gtx)
	}

	return dims
}

func (dialog *Dialog) applyWhenSettled(gtx Context) {
	collected := dialog.collect(dialog.app)

	if collected == dialog.saved && !dialog.trig.changed() {
		dialog.pending = false
		return
	}

	if !dialog.pending || collected != dialog.pendingSettings {
		dialog.pending, dialog.pendingSettings, dialog.pendingSince = true, collected, gtx.Now
	}

	wait := dialog.pendingSince.Add(applyDelay)

	if gtx.Now.Before(wait) {
		gtx.Execute(op.InvalidateCmd{At: wait})
		return
	}

	dialog.pending = false
	dialog.commit(dialog.app)
}

func vaultSummary(app base.Host) string {
	data := app.Vault().Snapshot()
	return fmt.Sprintf("%d hosts, %d keys, %d snippets.", len(data.Hosts), len(data.Keys), len(data.Snippets))
}

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)

func (dialog *Dialog) SetPage(index int) {
	dialog.page = index
	dialog.list.Position = layout.Position{}
	dialog.list.Smooth = true
	dialog.swap.Set(0)
}

var appIconStyles = []string{config.AppIconDark, config.AppIconLight}
