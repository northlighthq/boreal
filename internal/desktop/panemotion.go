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

func (parent *node) split(added *Pane, vertical bool) {
	*parent = node{vertical: vertical, ratio: 0.5, first: &node{pane: parent.pane}, second: &node{pane: added}}
	parent.open.Set(0)
}

func (node *node) leave(closed *node, blank bool) *leavingPane {
	leaving := &leavingPane{pane: closed.pane, vertical: node.vertical, first: node.first == closed, blank: blank, share: 1 - node.ratio}

	if leaving.first {
		leaving.share = node.ratio
	}

	leaving.gone.Set(1)
	return leaving
}

func (leavingPane *leavingPane) place(total int, left float32) (full, remaining, paneAt, siblingAt int) {
	full = int(float32(total) * leavingPane.share)
	gap := int(float32(full) * left)
	remaining = total - gap

	if leavingPane.first {
		return full, remaining, gap - full, gap
	}

	return full, remaining, remaining, 0
}

func (workspace *workspace) layoutLeaving(app *App, gtx Context, tab *Tab, node *node, origin image.Point) Dimensions {
	leaving := node.leaving
	left := leaving.gone.Animate(gtx, 0, kit.Slow)

	if left <= 0 {
		node.leaving = nil
		return workspace.layoutNode(app, gtx, tab, node, origin)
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
	node.leaving = nil
	sibling := gtx
	sibling.Constraints.Max = size.Sub(along(total - remaining))
	sibling.Constraints.Min = sibling.Constraints.Max
	moved := op.Offset(along(siblingAt)).Push(gtx.Ops)
	workspace.layoutNode(app, sibling, tab, node, origin.Add(along(siblingAt)))
	moved.Pop()
	node.leaving = leaving

	closing := gtx.Disabled()
	closing.Constraints.Max = size.Sub(along(total - full))
	closing.Constraints.Min = closing.Constraints.Max
	defer op.Offset(along(paneAt)).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, left).Pop()

	if leaving.blank {
		kit.Fill(closing, app.th().Editor)
	}

	if !leaving.blank {
		leaving.pane.view.Layout(closing)
	}

	width := gtx.Dp(dividerWidth)
	edge := image.Rectangle{Max: size.Sub(along(total - width))}

	if leaving.first {
		edge = edge.Add(along(full - width))
	}

	kit.Rect(gtx, edge, app.th().Divider)
	return Dimensions{Size: size}
}
