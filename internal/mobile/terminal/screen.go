package terminal

import (
	"image"
	"image/color"
	"io"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/session"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/mobile/hosts"
	"github.com/windgatesh/windgate/internal/mobile/snippets"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const (
	topHeight   = unit.Dp(56)
	compactMax  = unit.Dp(320)
	compactExit = unit.Dp(360)
	compactPad  = unit.Dp(4)
	mimeText    = "application/text"
	minFontSize = 9
	maxFontSize = 24
)

type Screen struct {
	app   Host
	entry *Session
	bar   keyBar
	back  widget.Clickable
	kbd   widget.Clickable
	more  widget.Clickable

	retry  widget.Clickable
	close  widget.Clickable
	cancel widget.Clickable
	paste  bool
	copy   bool

	compact bool
}

func NewScreen(app Host, entry *Session) *Screen {
	return &Screen{app: app, entry: entry}
}

func (screen *Screen) Session() *Session { return screen.entry }

func (screen *Screen) Title() string { return screen.entry.Host.Title() }

func (screen *Screen) FullScreen() bool { return true }

func (screen *Screen) Refocus() { screen.entry.View.Focus() }

func (screen *Screen) Layout(gtx Context) Dimensions {
	toolkit := screen.app.Kit()
	th := toolkit.Th
	st := screen.entry.State()

	if screen.back.Clicked(gtx) {
		screen.app.Pop()
	}

	if screen.kbd.Clicked(gtx) {
		screen.entry.View.ShowKeyboard()
	}

	if screen.more.Clicked(gtx) || screen.bar.menu.Clicked(gtx) {
		screen.app.ShowSheet(screen.menu())
	}

	if screen.retry.Clicked(gtx) {
		screen.entry.Sess.Reconnect()
	}

	if screen.close.Clicked(gtx) || screen.cancel.Clicked(gtx) {
		screen.app.Close(screen.entry)
	}

	if screen.paste {
		screen.paste = false
		gtx.Execute(clipboard.ReadCmd{Tag: screen.entry.View})
	}

	if screen.copy {
		screen.copy = false

		if text := screen.entry.View.VisibleText(); text != "" {
			gtx.Execute(clipboard.WriteCmd{Type: mimeText, Data: io.NopCloser(strings.NewReader(text))})
			screen.app.Notify("Copied", "The text on screen is on the clipboard.")
		}
	}

	size := gtx.Constraints.Max
	kit.Rect(gtx, image.Rectangle{Max: size}, th.Background)
	compact := screen.fits(gtx, size.Y) && st == session.Connected
	screen.compact = compact
	screen.entry.View.Padding = 0

	if compact {
		screen.entry.View.Padding = compactPad
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			if compact {
				return Dimensions{}
			}

			return screen.top(gtx, st)
		}),
		layout.Flexed(1, func(gtx Context) Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max

			switch st {
			case session.Connecting:
				if len(screen.entry.Sess.Steps()) > 0 {
					return screen.connecting(gtx)
				}
			case session.Failed:
				return screen.failed(gtx)
			}

			return screen.entry.View.Layout(gtx)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if st != session.Connected {
				return Dimensions{}
			}

			return screen.bar.Layout(gtx, toolkit, screen.entry, compact)
		}),
	)
}

func (screen *Screen) Immersive() bool { return screen.compact }

func (screen *Screen) fits(gtx Context, height int) bool {
	if screen.compact {
		return height < gtx.Dp(compactExit)
	}

	return height < gtx.Dp(compactMax)
}

func (screen *Screen) top(gtx Context, st session.State) Dimensions {
	toolkit := screen.app.Kit()
	th := toolkit.Th
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(topHeight))
	kit.Rect(gtx, image.Rectangle{Max: size}, th.Panel)
	kit.Rect(gtx, image.Rect(0, size.Y-max(gtx.Dp(1)/2, 1), size.X, size.Y), th.Divider)
	gtx.Constraints = layout.Exact(size)

	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 4}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.IconButton(gtx, toolkit, &screen.back, icons.LucideArrowLeft, "Back", th.Text)
			})
		}),
		layout.Rigid(ui.Gap(4)),
		layout.Flexed(1, func(gtx Context) Dimensions {
			gtx.Constraints.Min.Y = 0

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextBody + 1, Weight: font.SemiBold, MaxLines: 1}, screen.entry.Host.Title())
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					label, tint := StatusText(toolkit, screen.entry)

					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions { return Dot(gtx, tint) }),
						layout.Rigid(ui.Gap(6)),
						layout.Rigid(func(gtx Context) Dimensions {
							return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextCaption, Color: th.TextMuted, MaxLines: 1}, label)
						}),
					)
				}),
			)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if st != session.Connected {
				return Dimensions{}
			}

			return ui.IconButton(gtx, toolkit, &screen.kbd, icons.Keyboard, "Show the keyboard", th.Text)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Right: 4}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.IconButton(gtx, toolkit, &screen.more, icons.LucideMore, "Session menu", th.Text)
			})
		}),
	)
}

func (screen *Screen) connecting(gtx Context) Dimensions {
	toolkit := screen.app.Kit()
	th := toolkit.Th
	steps := screen.entry.Sess.Steps()
	gtx.Execute(op.InvalidateCmd{})

	return layout.Inset{Left: 28, Right: 28}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
			gtx.Constraints.Min = image.Point{}
			rows := []layout.FlexChild{
				layout.Rigid(func(gtx Context) Dimensions {
					return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextBar, Weight: font.SemiBold, MaxLines: 1}, "Connecting to "+screen.entry.Host.Title())
				}),
				layout.Rigid(ui.Gap(18)),
			}

			for index, step := range steps {
				last := index == len(steps)-1
				rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
					return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx Context) Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx Context) Dimensions {
								switch {
								case step.Error:
									return icons.Close.Layout(gtx, 18, th.Danger)
								case last:
									return Dot(gtx, th.Warning)
								}

								return icons.Check.Layout(gtx, 18, th.Accent)
							}),
							layout.Rigid(ui.Gap(12)),
							layout.Flexed(1, func(gtx Context) Dimensions {
								tint := th.TextMuted

								if last {
									tint = th.Text
								}

								return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextSub, Color: tint, MaxLines: 2}, step.Text)
							}),
						)
					})
				}))
			}

			rows = append(rows,
				layout.Rigid(ui.Gap(18)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Button(gtx, toolkit, &screen.cancel, ui.Secondary, nil, "Cancel", true)
				}),
			)

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	})
}

func (screen *Screen) failed(gtx Context) Dimensions {
	toolkit := screen.app.Kit()
	title, msg := "Disconnected", "The connection was closed."

	if err := screen.entry.Err(); err != nil {
		title, msg = sshx.Explain(err, screen.entry.Host.Port)
	}

	return ui.Empty(gtx, toolkit, icons.LucideUnplug, title, msg,
		func(gtx Context) Dimensions {
			return ui.Button(gtx, toolkit, &screen.retry, ui.Primary, icons.Refresh, "Try again", true)
		},
		func(gtx Context) Dimensions {
			return ui.Button(gtx, toolkit, &screen.close, ui.Secondary, nil, "Close session", true)
		},
	)
}

func (screen *Screen) menu() *ui.Sheet {
	settings := screen.app.Settings()
	size := int(settings.FontSize)

	return &ui.Sheet{
		Title:    screen.entry.Host.Title(),
		Subtitle: hosts.Target(screen.entry.Host),
		Items: []ui.SheetItem{
			{Icon: icons.Paste, Label: "Paste", Do: func() { screen.paste = true; screen.app.Invalidate() }},
			{Icon: icons.Copy, Label: "Copy screen", Do: func() { screen.copy = true; screen.app.Invalidate() }},
			{Icon: icons.Snippet, Label: "Run a snippet", Do: screen.showSnippets},
			{Icon: icons.Add, Label: "Larger text", Value: strconv.Itoa(size+1) + " pt", Do: func() { screen.zoom(1) }},
			{Icon: icons.Minus, Label: "Smaller text", Value: strconv.Itoa(size-1) + " pt", Do: func() { screen.zoom(-1) }},
			{Icon: icons.Refresh, Label: "Reconnect", Do: func() { screen.entry.Sess.Reconnect() }},
			{Icon: icons.LucideUnplug, Label: "Disconnect", Danger: true, Do: func() { screen.app.Close(screen.entry) }},
		},
	}
}

func (screen *Screen) showSnippets() {
	all := screen.app.Data().Snippets

	if len(all) == 0 {
		screen.app.Notify("No snippets yet", "Add them in Settings › Snippets.")
		return
	}

	items := make([]ui.SheetItem, len(all))

	for index, snippet := range all {
		items[index] = ui.SheetItem{Icon: icons.Snippet, Label: snippets.Label(snippet), Do: func() {
			screen.entry.View.SendText(snippets.Payload(snippet))
		}}
	}

	screen.app.ShowSheet(&ui.Sheet{Title: "Run a snippet", Subtitle: "Sent to " + screen.entry.Host.Title(), Items: items})
}

func (screen *Screen) zoom(distance float32) {
	settings := screen.app.Settings()
	settings.FontSize = min(max(settings.FontSize+distance, minFontSize), maxFontSize)
	screen.app.UpdateSettings(settings)
}

func StatusText(toolkit *kit.Kit, entry *Session) (string, color.NRGBA) {
	th := toolkit.Th

	switch entry.State() {
	case session.Connecting:
		return "Connecting…", th.Warning
	case session.Connected:
		return "Connected · " + entry.Host.Address, th.Success
	case session.Failed:
		return "Connection failed", th.Danger
	}

	return "Disconnected", th.TextFaint
}

func Dot(gtx Context, tint color.NRGBA) Dimensions {
	side := gtx.Dp(8)
	area := image.Rectangle{Max: image.Pt(side, side)}
	kit.RRect(gtx, area, side/2, tint)
	return Dimensions{Size: area.Max}
}
