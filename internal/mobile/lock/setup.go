package lock

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/mobile/ui"
)

type Setup struct {
	app   ui.Host
	pass  widget.Editor
	again widget.Editor
	save  widget.Clickable
	list  widget.List
	err   string
	bad   *widget.Editor
}

func (setup *Setup) help(ed *widget.Editor) string {
	if setup.bad != ed {
		return ""
	}

	return setup.err
}

func NewSetup(app ui.Host) *Setup {
	setup := &Setup{app: app}
	ui.SetupField(&setup.pass, key.HintPassword, true)
	ui.SetupField(&setup.again, key.HintPassword, true)
	return setup
}

func (setup *Setup) Layout(gtx Context) Dimensions {
	toolkit := setup.app.Kit()
	th := toolkit.Th

	if setup.save.Clicked(gtx) {
		setup.apply()
	}

	gtx.Constraints.Min = gtx.Constraints.Max

	return ui.Page(gtx, &setup.list,
		func(gtx Context) Dimensions {
			return layout.Inset{Top: 40}.Layout(gtx, func(gtx Context) Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions {
						side := gtx.Dp(64)
						area := image.Rectangle{Max: image.Pt(side, side)}
						kit.RRect(gtx, area, gtx.Dp(20), kit.Fade(th.Accent, 0.12))
						gtx.Constraints = layout.Exact(area.Max)
						return layout.Center.Layout(gtx, func(gtx Context) Dimensions { return icons.Lock.Layout(gtx, 30, th.Accent) })
					}),
					layout.Rigid(ui.Gap(20)),
					layout.Rigid(func(gtx Context) Dimensions {
						return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextBar + 3, Weight: font.SemiBold, Align: text.Middle}, "Protect your vault")
					}),
					layout.Rigid(ui.Gap(8)),
					layout.Rigid(func(gtx Context) Dimensions {
						return toolkit.Label(gtx, kit.TextStyle{Size: ui.TextSub, Color: th.TextMuted, Align: text.Middle, MaxLines: 5},
							"This device can't keep Windgate's key in its secure storage. Choose a master password so your hosts and keys stay encrypted.")
					}),
				)
			})
		},
		func(gtx Context) Dimensions {
			return ui.Field(gtx, toolkit, &setup.pass, ui.FieldOpts{Label: "Master password", Hint: "At least 10 characters", Invalid: setup.bad == &setup.pass, Help: setup.help(&setup.pass)})
		},
		func(gtx Context) Dimensions {
			return ui.Field(gtx, toolkit, &setup.again, ui.FieldOpts{Label: "Repeat it", Invalid: setup.bad == &setup.again, Help: setup.help(&setup.again)})
		},
		func(gtx Context) Dimensions {
			return ui.Button(gtx, toolkit, &setup.save, ui.Primary, icons.Lock, "Set password", true)
		},
	)
}

func (setup *Setup) apply() {
	if err := vault.CheckPassword(setup.pass.Text(), setup.again.Text()); err != nil {
		setup.bad, setup.err = ui.PasswordField(err, &setup.pass, &setup.again), ui.Sentence(err)
		return
	}

	if err := setup.app.Vault().SetPassword("", setup.pass.Text()); err != nil {
		setup.bad, setup.err = &setup.pass, ui.Sentence(err)
		return
	}

	setup.bad, setup.err = nil, ""
	setup.pass.SetText("")
	setup.again.SetText("")
	setup.app.Invalidate()
}
