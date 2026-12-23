package hosts

import (
	"image"
	"io"
	"slices"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

func (p *Panel) draggable(a base.Host, gtx C, d *widget.Draggable, row layout.Widget, label string, ic *icons.Icon) D {
	moved := d.Dragging() && d.Pos().X*d.Pos().X+d.Pos().Y*d.Pos().Y > float32(gtx.Dp(dragThreshold)*gtx.Dp(dragThreshold))

	if d.Dragging() {
		p.moved = moved
	}

	if moved {
		p.dragNow = true
	}

	at := p.pressAt[d]

	if at == nil {
		at = new(f32.Point)
		p.pressAt[d] = at
	}

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: at, Kinds: pointer.Press})

		if !ok {
			break
		}

		if e, ok := ev.(pointer.Event); ok {
			*at = e.Position
		}
	}

	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	dims := d.Layout(gtx, row, func(gtx C) D {
		if !moved {
			return D{}
		}

		defer op.Offset(at.Round().Add(image.Pt(gtx.Dp(14), gtx.Dp(12)))).Push(gtx.Ops).Pop()
		return p.ghost(a, gtx, label, ic)
	})
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, at)
	area.Pop()
	return dims
}

func (p *Panel) ghost(a base.Host, gtx C, label string, ic *icons.Icon) D {
	k := a.Kit()
	th := a.Kit().Th
	gtx.Constraints.Min = image.Point{}
	return k.Surface(gtx, kit.SurfaceOpts{Radius: th.RadiusSmall, Fill: th.Popup, Shadow: true}, func(gtx C) D {
		return layout.Inset{Left: 8, Right: 10, Top: 4, Bottom: 4}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return ic.Layout(gtx, 14, th.TextMuted) }),
				layout.Rigid(kit.Gap(6)),
				layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall}, label) }),
			)
		})
	})
}

func (p *Panel) dropArea(a base.Host, gtx C, tag *bool, size image.Point) {
	if p.dragging && p.over[tag] {
		th := a.Kit().Th
		r := image.Rect(gtx.Dp(6), 1, size.X-gtx.Dp(6), size.Y-1)
		kit.RRect(gtx, r, gtx.Dp(th.RadiusSmall), kit.Fade(th.Text, 0.06))
		kit.Border(gtx, r, gtx.Dp(th.RadiusSmall), 1, th.FieldLine)
	}

	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
}

func (p *Panel) acceptDrop(a base.Host, gtx C, tag *bool, folder string) {
	for {
		ev, ok := gtx.Event(
			transfer.TargetFilter{Target: tag, Type: hostMime},
			transfer.TargetFilter{Target: tag, Type: folderMime},
			pointer.Filter{Target: tag, Kinds: pointer.Enter | pointer.Leave},
		)

		if !ok {
			return
		}

		switch e := ev.(type) {
		case pointer.Event:
			p.over[tag] = e.Kind == pointer.Enter
		case transfer.CancelEvent:
			p.over[tag] = false
		case transfer.DataEvent:
			p.over[tag] = false
			rc := e.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()

			if p.moved {
				p.moved = false
				p.drop(a, e.Type, string(b), folder)
			}
		}
	}
}

func (p *Panel) drop(a base.Host, mime, value, folder string) {
	switch mime {
	case hostMime:
		a.Vault().MoveHost(value, folder)
	case folderMime:
		if folder == value || vault.FolderParent(value) == folder {
			return
		}

		to := vault.CleanFolder(folder + vault.FolderSep + vault.FolderName(value))

		if slices.Contains(p.folders, to) {
			a.Toasts().Error("Folder already exists", "A folder named “"+vault.FolderName(to)+"” already exists there.")
			return
		}

		a.Vault().RenameFolder(value, to)
	}
}
