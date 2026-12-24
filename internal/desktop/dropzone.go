package desktop

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/session"
)

func (app *App) dragHover(over bool) {
	app.dragOver.Store(over)
	app.Invalidate()
}

func (app *App) dropText() (title, detail string, ok bool) {
	pane := app.ws.activePane()

	switch {
	case pane == nil:
		return "Open a session first", "Drop files on an SSH session to upload them.", false
	case pane.sess.Kind != session.SSH:
		return "Drop to paste the paths", "They are typed into " + pane.sess.Title() + ".", true
	}

	dir := app.tools.sftp.Dir(pane.sess.ID)

	if dir == "" {
		return "Drop to upload", "Files go to the current folder on " + pane.sess.Title() + ".", true
	}

	return "Drop to upload", "To " + dir + " on " + pane.sess.Title(), true
}

func (app *App) dropOverlay(gtx Context) {
	ui := app.kit
	th := ui.Th
	progress := ui.Animated(gtx, kit.Key(&app.dragOver, 0), kit.B2F(app.dragOver.Load()), kit.Normal)

	if progress <= 0 {
		return
	}

	size := gtx.Constraints.Max
	kit.Rect(gtx, image.Rectangle{Max: size}, kit.Fade(th.Scrim, progress))

	title, detail, ok := app.dropText()
	accent := th.Accent

	if !ok {
		accent = th.TextMuted
	}

	pad := gtx.Dp(14)
	zone := image.Rect(pad, pad, size.X-pad, size.Y-pad)
	kit.RRect(gtx, zone, gtx.Dp(th.RadiusLarge), kit.Fade(accent, 0.08*progress))
	kit.Border(gtx, zone, gtx.Dp(th.RadiusLarge), 2, kit.Fade(accent, 0.8*progress))

	rec := op.Record(gtx.Ops)
	cg := gtx
	cg.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(420), size.Y)}
	dims := layout.UniformInset(24).Layout(cg, func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return icons.CloudUpload.Layout(gtx, 40, kit.Fade(accent, progress)) }),
			layout.Rigid(kit.Gap(12)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeLarge, Weight: font.SemiBold, Color: kit.Fade(th.Text, progress)}, title)
			}),
			layout.Rigid(kit.Gap(4)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: kit.Fade(th.TextMuted, progress), MaxLines: 2}, detail)
			}),
		)
	})
	body := rec.Stop()

	at := image.Pt((size.X-dims.Size.X)/2, (size.Y-dims.Size.Y)/2)
	off := op.Offset(at).Push(gtx.Ops)
	ui.SurfaceRect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(th.RadiusLarge), kit.Fade(th.Popup, progress), true)
	body.Add(gtx.Ops)
	off.Pop()
}
