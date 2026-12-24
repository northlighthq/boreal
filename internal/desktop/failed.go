package desktop

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/hosts"
)

type failure struct {
	start  time.Time
	orbit  float64
	shown  time.Time
	retry  widget.Clickable
	edit   widget.Clickable
	banner widget.Clickable
}

func (pane *Pane) failed() bool {
	st, _ := pane.sess.State()
	return pane.sess.Kind == session.SSH && st == session.Failed
}

func (pane *Pane) lost() bool {
	st, _ := pane.sess.State()
	return pane.sess.Kind == session.SSH && st == session.Closed
}

func (app *App) failedView(gtx Context, pane *Pane) {
	ui := app.kit
	th := app.th()
	failure := &pane.failure
	host := pane.sess.Target().Host

	if failure.retry.Clicked(gtx) {
		pane.sess.Reconnect()
	}

	if failure.edit.Clicked(gtx) && host.ID != "" {
		app.OpenDocked(base.Right, hosts.NewEditor(app, host))
	}

	_, err := pane.sess.State()
	port := host.Port

	if port == 0 {
		port = 22
	}

	title, hint := sshx.Explain(err, port)
	seconds := gtx.Now.Sub(failure.start).Seconds()

	reveal := func(delay float64, content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			x := easeOut(max(0, min(1, (seconds-delay)/0.45)))
			rec := op.Record(gtx.Ops)
			dims := content(gtx)
			call := rec.Stop()

			if x <= 0 {
				return dims
			}

			if x >= 1 {
				call.Add(gtx.Ops)
				return dims
			}
			off := op.Offset(image.Pt(0, int(float32(gtx.Dp(10))*(1-x)))).Push(gtx.Ops)
			opa := paint.PushOpacity(gtx.Ops, x)
			call.Add(gtx.Ops)
			opa.Pop()
			off.Pop()
			return dims
		})
	}

	app.brandStage(gtx, 1, false, title, th.Danger,
		func(gtx Context) Dimensions { return app.stepList(gtx, pane, false) },
		func(gtx Context) Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				reveal(0.5, func(gtx Context) Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(460))
					return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 3, Align: text.Middle}, hint)
				}),
				layout.Rigid(kit.Gap(22)),
				reveal(0.6, func(gtx Context) Dimensions {
					children := []layout.FlexChild{
						layout.Rigid(func(gtx Context) Dimensions {
							return ui.Button(gtx, &failure.retry, kit.Primary, icons.Refresh, "Try again")
						}),
					}

					if host.ID != "" {
						children = append(children, layout.Rigid(kit.Gap(6)),
							layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, &failure.edit, kit.Ghost, nil, "Edit host") }))
					}

					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
				}),
			)
		})
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
}

func (app *App) lostBanner(gtx Context, pane *Pane) {
	ui := app.kit
	th := app.th()
	failure := &pane.failure

	if failure.banner.Clicked(gtx) {
		pane.sess.Reconnect()
	}

	size := gtx.Constraints.Max
	rec := op.Record(gtx.Ops)
	cg := gtx
	cg.Constraints = layout.Constraints{Max: image.Pt(min(size.X-gtx.Dp(32), gtx.Dp(440)), size.Y)}
	dims := layout.Inset{Left: 14, Right: 8, Top: 8, Bottom: 8}.Layout(cg, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return kit.Dot(gtx, th.Danger, 8) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, MaxLines: 1}, "Connection lost")
			}),
			layout.Rigid(kit.Gap(12)),
			layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, &failure.banner, kit.Primary, nil, "Reconnect") }),
		)
	})
	body := rec.Stop()

	if failure.shown.IsZero() {
		failure.shown = gtx.Now
	}

	x := easeOut(gtx.Now.Sub(failure.shown).Seconds() / 0.35)

	if x < 1 {
		gtx.Execute(op.InvalidateCmd{})
	}

	app.bannerLift = max(app.bannerLift, int(float32(dims.Size.Y+gtx.Dp(16))*x))
	at := image.Pt((size.X-dims.Size.X)/2, size.Y-dims.Size.Y-gtx.Dp(16)+int(float32(gtx.Dp(28))*(1-x)))
	off := op.Offset(at).Push(gtx.Ops)
	opa := paint.PushOpacity(gtx.Ops, x)
	ui.SurfaceRect(gtx, image.Rectangle{Max: dims.Size}, dims.Size.Y/2, th.Popup, true)
	body.Add(gtx.Ops)
	opa.Pop()
	off.Pop()
}
