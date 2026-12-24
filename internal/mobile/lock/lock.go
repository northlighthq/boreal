package lock

import (
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/common/mark"
	"github.com/windgatesh/windgate/internal/mobile/ui"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

type Screen struct {
	app    ui.Host
	pass   widget.Editor
	unlock widget.Clickable
	reveal widget.Clickable
	shown  bool
	err    string
	focus  bool

	keyboardUntil time.Time
	keyboardNext  time.Time
}

const (
	keyboardRetry = 1500 * time.Millisecond
	keyboardStep  = 250 * time.Millisecond
)

func New(app ui.Host) *Screen {
	screen := &Screen{app: app, focus: true}
	ui.SetupField(&screen.pass, key.HintPassword, true)
	return screen
}

func (screen *Screen) Refocus() {
	screen.focus = true
}

func (screen *Screen) Layout(gtx Context) Dimensions {
	toolkit := screen.app.Kit()
	th := toolkit.Th

	for {
		ev, ok := screen.pass.Update(gtx)

		if !ok {
			break
		}

		if _, ok := ev.(widget.SubmitEvent); ok {
			screen.try()
		}
	}

	if screen.unlock.Clicked(gtx) {
		screen.try()
	}

	if screen.reveal.Clicked(gtx) {
		screen.shown = !screen.shown
		screen.pass.Mask = '•'

		if screen.shown {
			screen.pass.Mask = 0
		}
	}

	if screen.focus {
		screen.focus = false
		screen.keyboardUntil = gtx.Now.Add(keyboardRetry)
		gtx.Execute(key.FocusCmd{Tag: &screen.pass})
	}

	if gtx.Now.Before(screen.keyboardUntil) && screen.pass.Len() == 0 && !gtx.Now.Before(screen.keyboardNext) {
		screen.keyboardNext = gtx.Now.Add(keyboardStep)
		gtx.Execute(key.SoftKeyboardCmd{Show: true})
		gtx.Execute(op.InvalidateCmd{At: screen.keyboardNext})
	}

	gtx.Constraints.Min = gtx.Constraints.Max

	return layout.Inset{Left: 28, Right: 28}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Center.Layout(gtx, func(gtx Context) Dimensions {
			gtx.Constraints.Min = image.Point{}
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(380))

			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return mark.Layout(gtx, th.Name, 56)
				}),
				layout.Rigid(ui.Gap(24)),
				layout.Rigid(func(gtx Context) Dimensions {
					return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextBar + 3, Weight: font.SemiBold, Align: text.Middle}, "Windgate is locked")
				}),
				layout.Rigid(ui.Gap(8)),
				layout.Rigid(func(gtx Context) Dimensions {
					return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextSub, Color: th.TextMuted, Align: text.Middle, MaxLines: 3}, "Enter your master password to open your hosts and keys.")
				}),
				layout.Rigid(ui.Gap(28)),
				layout.Rigid(func(gtx Context) Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					ic := icons.Visibility

					if screen.shown {
						ic = icons.VisibilityOff
					}

					return ui.Field(gtx, toolkit, &screen.pass, ui.FieldOpts{
						Hint:    "Master password",
						Invalid: screen.err != "",
						Help:    screen.err,
						Trailing: func(gtx Context) Dimensions {
							return ui.IconButton(gtx, toolkit, &screen.reveal, ic, "Show or hide the password", th.TextMuted)
						},
					})
				}),
				layout.Rigid(ui.Gap(14)),
				layout.Rigid(func(gtx Context) Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return ui.Button(gtx, toolkit, &screen.unlock, ui.Primary, icons.Lock, "Unlock", true)
				}),
			)
		})
	})
}

func (screen *Screen) try() {
	if err := screen.app.Vault().Unlock(screen.pass.Text()); err != nil {
		screen.err = "That password isn't right."
		screen.pass.SetText("")
		return
	}

	screen.err = ""
	screen.pass.SetText("")
	screen.app.Invalidate()
}
