package desktop

import (
	"image"

	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/northlighthq/windgate/internal/common/kit"
)

type leavingPane struct {
	pane     *Pane
	vertical bool
	first    bool
	blank    bool
	share    float32
	gone     kit.Anim
}

func (n *node) split(added *Pane, vertical bool) {
	*n = node{vertical: vertical, ratio: 0.5, a: &node{pane: n.pane}, b: &node{pane: added}}
	n.open.Set(0)
}

func (n *node) leave(closed *node, blank bool) *leavingPane {
	leaving := &leavingPane{pane: closed.pane, vertical: n.vertical, first: n.a == closed, blank: blank, share: 1 - n.ratio}

	if leaving.first {
		leaving.share = n.ratio
	}

	leaving.gone.Set(1)
	return leaving
}

func (l *leavingPane) place(total int, left float32) (full, remaining, paneAt, siblingAt int) {
	full = int(float32(total) * l.share)
	gap := int(float32(full) * left)
	remaining = total - gap

	if l.first {
		return full, remaining, gap - full, gap
	}

	return full, remaining, remaining, 0
}

func (w *workspace) layoutLeaving(a *App, gtx C, t *Tab, n *node, origin image.Point) D {
	leaving := n.leaving
	left := leaving.gone.Animate(gtx, 0, kit.Slow)

	if left <= 0 {
		n.leaving = nil
		return w.layoutNode(a, gtx, t, n, origin)
	}

	size := gtx.Constraints.Max
	defer clipRect(gtx, size).Pop()

	along := func(length int) image.Point {
		if leaving.vertical {
			return image.Pt(length, 0)
		}

		return image.Pt(0, length)
	}

	total := size.Y

	if leaving.vertical {
		total = size.X
	}

	full, remaining, paneAt, siblingAt := leaving.place(total, left)
	n.leaving = nil
	sibling := gtx
	sibling.Constraints.Max = size.Sub(along(total - remaining))
	sibling.Constraints.Min = sibling.Constraints.Max
	moved := op.Offset(along(siblingAt)).Push(gtx.Ops)
	w.layoutNode(a, sibling, t, n, origin.Add(along(siblingAt)))
	moved.Pop()
	n.leaving = leaving

	closing := gtx.Disabled()
	closing.Constraints.Max = size.Sub(along(total - full))
	closing.Constraints.Min = closing.Constraints.Max
	defer op.Offset(along(paneAt)).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, left).Pop()

	if leaving.blank {
		kit.Fill(closing, a.th().Editor)
	}

	if !leaving.blank {
		leaving.pane.view.Layout(closing)
	}

	width := gtx.Dp(dividerWidth)
	edge := image.Rectangle{Max: size.Sub(along(total - width))}

	if leaving.first {
		edge = edge.Add(along(full - width))
	}

	kit.Rect(gtx, edge, a.th().Divider)
	return D{Size: size}
}
