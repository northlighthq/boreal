package desktop

import (
	"image"
	"math"
	"strconv"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/sshx"
)

type connecting struct {
	start     time.Time
	left      time.Time
	orbit     float64
	cancel    widget.Clickable
	cancelled bool
}

const (
	solPlaySize  = 96
	stageFadeIn  = 220 * time.Millisecond
	stageFadeOut = 320 * time.Millisecond
)

func easeOut(x float64) float32 {
	x = min(max(x, 0), 1)
	return float32(1 - math.Pow(1-x, 3))
}

func (app *App) paneOverlay(gtx Context, pane *Pane) {
	if pane.asker != nil {
		if pr := app.prompts.find(pane.asker); pr != nil {
			app.promptInline(gtx, pr)
			return
		}
	}

	cv, failure := &pane.connecting, &pane.failure
	now := gtx.Now

	switch {
	case pane.isConnecting():
		if cv.start.IsZero() {
			cv.start, cv.left = now, time.Time{}

			if !failure.start.IsZero() {
				cv.start = now.Add(-stageFadeIn)
			}
		}

		failure.start = time.Time{}
		seconds := now.Sub(cv.start).Seconds()
		app.connectingView(gtx, pane, seconds, easeOut(seconds/stageFadeIn.Seconds()))
	case pane.failed():
		if failure.start.IsZero() {
			failure.start = now

			if !cv.start.IsZero() {
				failure.orbit = now.Sub(cv.start).Seconds()
			}
		}

		cv.start = time.Time{}
		app.failedView(gtx, pane)
	default:
		if !cv.start.IsZero() {
			cv.left, cv.orbit, cv.start = now, now.Sub(cv.start).Seconds(), time.Time{}
		}

		failure.start = time.Time{}

		if wait := now.Sub(cv.left); !cv.left.IsZero() && wait < stageFadeOut {
			app.connectingView(gtx, pane, cv.orbit+wait.Seconds(), 1-easeOut(wait.Seconds()/stageFadeOut.Seconds()))
		}

		if pane.lost() {
			app.lostBanner(gtx, pane)
		} else {
			failure.shown = time.Time{}
		}
	}
}

func (app *App) connectingView(gtx Context, pane *Pane, progress float64, opacity float32) {
	ui := app.kit
	th := app.th()
	cv := &pane.connecting

	if cv.cancel.Clicked(gtx) {
		cv.cancelled = true
	}

	who := sshx.User(pane.sess.Target().Host) + "@" + pane.sess.Target().Host.Address

	app.brandStage(gtx, opacity, true, "Connecting to "+who, th.Text,
		func(gtx Context) Dimensions { return app.stepList(gtx, pane, true) },
		func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, &cv.cancel, kit.Ghost, nil, "Cancel") }),
				layout.Rigid(kit.Gap(10)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, strconv.Itoa(int(progress))+" s")
				}),
			)
		})
	gtx.Execute(op.InvalidateCmd{})
}

func (pane *Pane) isConnecting() bool {
	st, _ := pane.sess.State()
	return pane.sess.Kind == session.SSH && st == session.Connecting
}

func (app *App) promptInline(gtx Context, pr *prompt) {
	th := app.th()
	ui := app.kit
	size := gtx.Constraints.Max
	kit.Rect(gtx, image.Rectangle{Max: size}, th.Editor)

	if pr.handle(gtx) {
		return
	}

	dialogOpts := pr.opts(gtx)
	nested := gtx
	nested.Constraints = layout.Exact(size)
	layout.Center.Layout(nested, func(gtx Context) Dimensions {
		width := min(gtx.Constraints.Max.X-gtx.Dp(48), gtx.Dp(dialogOpts.Width))
		gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeLarge + 2, Weight: font.SemiBold}, dialogOpts.Title)
			}),
			layout.Rigid(kit.Gap(14)),
			layout.Rigid(dialogOpts.Body),
			layout.Rigid(kit.Gap(22)),
			layout.Rigid(func(gtx Context) Dimensions { return layout.E.Layout(gtx, dialogOpts.Footer) }),
		)
	})
}
