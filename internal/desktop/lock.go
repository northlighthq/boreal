package desktop

import (
	"errors"
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/mark"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/hello"
)

const (
	lockWidth     = 360
	lockRise      = unit.Dp(14)
	idleLockGrace = time.Second
)

type lockScreen struct {
	password widget.Editor
	unlock   widget.Clickable
	hello    widget.Clickable
	focused  bool
	busy     bool
	viaHello bool
	err      string
	result   chan error
}

func (app *App) LockVault() {
	if !app.CanLock() {
		msg := "Set one in Settings → Security to lock Windgate."

		if app.HelloAvailable() {
			msg = "Set one in Settings → Security, or set up " + hello.Name + ", to lock Windgate."
		}

		app.toasts.Info("No master password", msg)
		return
	}

	if err := app.vault.Lock(); err != nil {
		app.toasts.Error("Couldn't lock Windgate", err.Error())
		return
	}

	app.passes.clear()
	app.palette.Close()
	app.modal = nil
	app.docked = [2]base.Modal{}
	app.lock = lockScreen{}
	app.Invalidate()
}

func (app *App) lockInstantly() {
	app.LockVault()
	app.dissolve.instant = app.vault.Locked()
}

func (app *App) unlocked() {
	app.lock = lockScreen{}

	if app.modal == nil {
		app.ws.focusActive()
	}
}

func (app *App) idleLock(gtx Context) {
	if app.settings.LockAfter <= 0 || !app.CanLock() {
		return
	}

	last := app.started

	if moment := app.kit.LastActive(); moment.After(last) {
		last = moment
	}

	for _, tab := range app.ws.tabs {
		for _, pane := range tab.root.panes(nil) {
			if in := pane.view.LastInput(); in.After(last) {
				last = in
			}
		}
	}

	deadline := last.Add(time.Duration(app.settings.LockAfter) * time.Minute)

	if gtx.Now.After(deadline.Add(idleLockGrace)) {
		app.lockInstantly()
		return
	}

	if gtx.Now.After(deadline) {
		app.LockVault()
		return
	}

	gtx.Execute(op.InvalidateCmd{At: deadline})
}

func (app *App) lockLayout(gtx Context) {
	lockScreen := &app.lock
	ui := app.kit
	th := app.th()
	lockScreen.password.SingleLine = true
	lockScreen.password.Submit = true
	lockScreen.password.Mask = '•'

	select {
	case err := <-lockScreen.result:
		lockScreen.busy, lockScreen.viaHello = false, false

		switch {
		case err == nil:
			lockScreen.password.SetText("")
			lockScreen.err = ""
		case errors.Is(err, vault.ErrWrongPassword):
			lockScreen.err = "That isn't the master password."
		case errors.Is(err, hello.ErrCanceled):
			lockScreen.err = ""
		default:
			lockScreen.err = err.Error()
		}
	default:
	}

	submit := lockScreen.unlock.Clicked(gtx)

	for {
		ev, ok := lockScreen.password.Update(gtx)

		if !ok {
			break
		}

		if _, ok := ev.(widget.SubmitEvent); ok {
			submit = true
		}
	}

	if submit && !lockScreen.busy && lockScreen.password.Text() != "" {
		lockScreen.busy, lockScreen.err = true, ""
		lockScreen.result = make(chan error, 1)
		pass, result := lockScreen.password.Text(), lockScreen.result

		go func() {
			result <- app.vault.Unlock(pass)
			app.Invalidate()
		}()
	}

	hasPassword, canHello := app.vault.HasPassword(), app.canHello()

	if canHello && lockScreen.hello.Clicked(gtx) {
		app.unlockWithHello()
	}

	if !lockScreen.focused {
		gtx.Execute(key.FocusCmd{Tag: &lockScreen.password})
		lockScreen.focused = true
	}

	size := gtx.Constraints.Max
	opaque := th.Window
	opaque.A = 0xff
	kit.Rect(gtx, image.Rectangle{Max: size}, opaque)
	app.TitleBar(gtx)

	rise := int(float32(gtx.Dp(lockRise)) * (1 - app.dissolve.progress(gtx.Now)))
	defer op.Offset(image.Pt(0, rise)).Push(gtx.Ops).Pop()

	layout.Center.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(lockWidth))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.UniformInset(lockPadding).Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, lockContent(ui, lockScreen, hasPassword, canHello)...)
		})
	})
}

const lockPadding = unit.Dp(32)

func lockContent(ui *kit.Kit, lockScreen *lockScreen, hasPassword, canHello bool) []layout.FlexChild {
	th := ui.Th
	hint := "Enter your master password to continue."

	if canHello {
		hint = "Confirm it's you to continue."
	}

	wide := func(content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return content(gtx)
		})
	}

	children := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions { return mark.Layout(gtx, th.Name, 32) }),
		layout.Rigid(kit.Gap(20)),
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeLarge + 1, Weight: font.SemiBold, Align: text.Middle}, "Windgate is locked")
		}),
		layout.Rigid(kit.Gap(6)),
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted, Align: text.Middle, MaxLines: 2}, hint)
		}),
		layout.Rigid(kit.Gap(24)),
	}

	if canHello {
		label := "Unlock with " + hello.Name

		if lockScreen.viaHello {
			label = "Waiting for " + hello.Name + "…"
		}

		children = append(children, wide(func(gtx Context) Dimensions {
			return ui.Button(gtx, &lockScreen.hello, kit.Primary, icons.LucideFingerprint, label)
		}))
	}

	if canHello && hasPassword {
		children = append(children, layout.Rigid(kit.Gap(16)), wide(func(gtx Context) Dimensions { return lockDivider(gtx, ui) }), layout.Rigid(kit.Gap(16)))
	}

	if hasPassword {
		children = append(children, wide(func(gtx Context) Dimensions {
			fieldOpts := kit.FieldOpts{Icon: icons.Lock, Hint: "Master password", Invalid: lockScreen.err != ""}

			if canHello {
				fieldOpts.Trailing = func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &lockScreen.unlock, icons.ArrowRight, false, 22, 16, th.TextMuted)
				}
			}

			return ui.Field(gtx, &lockScreen.password, fieldOpts)
		}))
	}

	if hasPassword && !canHello {
		label := "Unlock"

		if lockScreen.busy {
			label = "Unlocking…"
		}

		children = append(children, layout.Rigid(kit.Gap(12)), wide(func(gtx Context) Dimensions {
			return ui.Button(gtx, &lockScreen.unlock, kit.Primary, nil, label)
		}))
	}

	return append(children, layout.Rigid(func(gtx Context) Dimensions {
		if lockScreen.err == "" {
			return Dimensions{}
		}

		return layout.Inset{Top: 12}.Layout(gtx, func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.Danger, Align: text.Middle, MaxLines: 2}, lockScreen.err)
		})
	}))
}

func lockDivider(gtx Context, ui *kit.Kit) Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx Context) Dimensions { return ui.Divider(gtx, false) }),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextFaint}, "or")
			})
		}),
		layout.Flexed(1, func(gtx Context) Dimensions { return ui.Divider(gtx, false) }),
	)
}

func (app *App) TitleBar(gtx Context) Dimensions {
	app.chrome.handleHeader(app, gtx)

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(headerHeight))
	gtx.Constraints = layout.Exact(size)
	moveArea(gtx, size)
	layout.Inset{Right: 8, Top: headerHeight - tabHeight}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.E.Layout(gtx, func(gtx Context) Dimensions { return app.chrome.windowControls(app, gtx) })
	})

	return Dimensions{Size: size}
}
