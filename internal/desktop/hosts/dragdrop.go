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

func (panel *Panel) draggable(app base.Host, gtx Context, draggable *widget.Draggable, row layout.Widget, label string, ic *icons.Icon) Dimensions {
	moved := draggable.Dragging() && draggable.Pos().X*draggable.Pos().X+draggable.Pos().Y*draggable.Pos().Y > float32(gtx.Dp(dragThreshold)*gtx.Dp(dragThreshold))

	if draggable.Dragging() {
		panel.moved = moved
	}

	if moved {
		panel.dragNow = true
	}

	at := panel.pressAt[draggable]

	if at == nil {
		at = new(f32.Point)
		panel.pressAt[draggable] = at
	}

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: at, Kinds: pointer.Press})

		if !ok {
			break
		}

		if pointerEvent, ok := ev.(pointer.Event); ok {
			*at = pointerEvent.Position
		}
	}

	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	dims := draggable.Layout(gtx, row, func(gtx Context) Dimensions {
		if !moved {
			return Dimensions{}
		}

		defer op.Offset(at.Round().Add(image.Pt(gtx.Dp(14), gtx.Dp(12)))).Push(gtx.Ops).Pop()
		return panel.ghost(app, gtx, label, ic)
	})
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, at)
	area.Pop()
	return dims
}

func (panel *Panel) ghost(app base.Host, gtx Context, label string, ic *icons.Icon) Dimensions {
	ui := app.Kit()
	th := app.Kit().Th
	gtx.Constraints.Min = image.Point{}
	return ui.Surface(gtx, kit.SurfaceOpts{Radius: th.RadiusSmall, Fill: th.Popup, Shadow: true}, func(gtx Context) Dimensions {
		return layout.Inset{Left: 8, Right: 10, Top: 4, Bottom: 4}.Layout(gtx, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return ic.Layout(gtx, 14, th.TextMuted) }),
				layout.Rigid(kit.Gap(6)),
				layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall}, label) }),
			)
		})
	})
}

func (panel *Panel) dropArea(app base.Host, gtx Context, tag *bool, size image.Point) {
	if panel.dragging && panel.over[tag] {
		th := app.Kit().Th
		area := image.Rect(gtx.Dp(6), 1, size.X-gtx.Dp(6), size.Y-1)
		kit.RRect(gtx, area, gtx.Dp(th.RadiusSmall), kit.Fade(th.Text, 0.06))
		kit.Border(gtx, area, gtx.Dp(th.RadiusSmall), 1, th.FieldLine)
	}

	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
}

func (panel *Panel) acceptDrop(app base.Host, gtx Context, tag *bool, folder string) {
	for {
		ev, ok := gtx.Event(
			transfer.TargetFilter{Target: tag, Type: hostMime},
			transfer.TargetFilter{Target: tag, Type: folderMime},
			pointer.Filter{Target: tag, Kinds: pointer.Enter | pointer.Leave},
		)

		if !ok {
			return
		}

		switch value := ev.(type) {
		case pointer.Event:
			panel.over[tag] = value.Kind == pointer.Enter
		case transfer.CancelEvent:
			panel.over[tag] = false
		case transfer.DataEvent:
			panel.over[tag] = false
			rc := value.Open()
			data, _ := io.ReadAll(rc)
			rc.Close()

			if panel.moved {
				panel.moved = false
				panel.drop(app, value.Type, string(data), folder)
			}
		}
	}
}

func (panel *Panel) drop(app base.Host, mime, value, folder string) {
	switch mime {
	case hostMime:
		app.Vault().MoveHost(value, folder)
	case folderMime:
		if folder == value || vault.FolderParent(value) == folder {
			return
		}

		to := vault.CleanFolder(folder + vault.FolderSep + vault.FolderName(value))

		if slices.Contains(panel.folders, to) {
			app.Toasts().Error("Folder already exists", "A folder named “"+vault.FolderName(to)+"” already exists there.")
			return
		}

		app.Vault().RenameFolder(value, to)
	}
}
