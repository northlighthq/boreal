package desktop

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/mark"
)

func (app *App) stepList(gtx Context, pane *Pane, live bool) Dimensions {
	ui := app.kit
	th := app.th()
	steps := pane.sess.Steps()

	if len(steps) > 0 {
		steps = steps[1:]
	}

	rowH := gtx.Dp(30)
	var rows []layout.FlexChild

	for index, st := range steps {
		current := live && index == len(steps)-1
		last := index == len(steps)-1
		rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
			x := easeOut(gtx.Now.Sub(st.At).Seconds() / 0.35)

			if x < 1 {
				gtx.Execute(op.InvalidateCmd{})
			}

			rec := op.Record(gtx.Ops)
			px := gtx.Dp(16)
			top := (rowH - px) / 2

			if !last {
				cx := px / 2
				kit.Rect(gtx, image.Rect(cx, top+px+gtx.Dp(4), cx+max(gtx.Dp(1), 1), rowH+top-gtx.Dp(4)), th.Divider)
			}

			off := op.Offset(image.Pt(0, top)).Push(gtx.Ops)

			switch {
			case st.Error:
				icons.Close.Layout(gtx, 16, th.Danger)
			case current:
				spinner(gtx, px, th.Accent, gtx.Now)
			default:
				icons.Check.Layout(gtx, 16, th.Accent)
			}

			off.Pop()

			col := th.TextMuted

			switch {
			case st.Error:
				col = th.Danger
			case current:
				col = th.Text
			}

			nested := gtx
			nested.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X-px-gtx.Dp(12), rowH)}
			lrec := op.Record(gtx.Ops)
			ld := ui.Label(nested, kit.TextStyle{Color: col, MaxLines: 1}, st.Text)
			label := lrec.Stop()
			off = op.Offset(image.Pt(px+gtx.Dp(12), (rowH-ld.Size.Y)/2)).Push(gtx.Ops)
			label.Add(gtx.Ops)
			off.Pop()
			call := rec.Stop()

			size := image.Pt(gtx.Constraints.Max.X, rowH)
			defer op.Offset(image.Pt(0, int(float32(gtx.Dp(6))*(1-x)))).Push(gtx.Ops).Pop()
			defer paint.PushOpacity(gtx.Ops, max(x, 0.01)).Pop()
			call.Add(gtx.Ops)
			return Dimensions{Size: size}
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (app *App) brandStage(gtx Context, opacity float32, live bool, title string, titleColor color.NRGBA, steps, extra layout.Widget) {
	ui := app.kit
	th := app.th()
	size := gtx.Constraints.Max

	if opacity < 1 {
		defer paint.PushOpacity(gtx.Ops, max(opacity, 0.01)).Pop()
	}

	kit.Rect(gtx, image.Rectangle{Max: size}, th.Editor)
	nested := gtx
	nested.Constraints = layout.Exact(size)
	layout.Center.Layout(nested, func(gtx Context) Dimensions {
		width := min(gtx.Constraints.Max.X-gtx.Dp(48), gtx.Dp(380))
		gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return mark.Paint(gtx, th.Name, 30, kit.Fade(th.TextFaint, 0.55)) }),
			layout.Rigid(kit.Gap(28)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeLarge, Weight: font.Medium, Color: titleColor, MaxLines: 2}, title)
			}),
			layout.Rigid(kit.Gap(22)),
			layout.Rigid(func(gtx Context) Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return steps(gtx)
			}),
			layout.Rigid(kit.Gap(12)),
			layout.Rigid(extra),
		)
	})
}
