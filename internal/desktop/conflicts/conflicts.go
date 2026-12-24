package conflicts

import (
	"context"
	"fmt"
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/cloudsync"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const (
	dialogWidth    = unit.Dp(620)
	columnGap      = unit.Dp(12)
	cardPadding    = unit.Dp(14)
	resolveTimeout = 90 * time.Second
	thisComputer   = "This computer"
	hiddenSecret   = "••••••••"
	emptyValue     = "—"
	maxValueLines  = 3
)

var kindNames = map[string]string{
	cloudsync.KindHost:      "Host",
	cloudsync.KindKey:       "Key",
	cloudsync.KindForward:   "Tunnel",
	cloudsync.KindSnippet:   "Snippet",
	cloudsync.KindTrigger:   "Trigger",
	cloudsync.KindKnownHost: "Known host",
}

type Dialog struct {
	host                base.Host
	list                []cloudsync.Conflict
	index               int
	choices             cloudsync.Choices
	dialog              kit.Dialog
	mine, theirs, later widget.Clickable
	done                chan error
	message             string
}

func New(host base.Host, list []cloudsync.Conflict) *Dialog {
	return &Dialog{host: host, list: list, choices: cloudsync.Choices{}}
}

func (dialog *Dialog) Layout(gtx Context) bool {
	ui := dialog.host.Kit()

	if closed := dialog.poll(); closed {
		return true
	}

	if dialog.later.Clicked(gtx) && dialog.done == nil {
		return true
	}

	if dialog.mine.Clicked(gtx) {
		dialog.choose(false)
	}

	if dialog.theirs.Clicked(gtx) {
		dialog.choose(true)
	}

	current := dialog.list[min(dialog.index, len(dialog.list)-1)]
	device := current.Device

	return ui.Dialog(gtx, &dialog.dialog, kit.DialogOpts{
		Title:    "Changed on two computers",
		Subtitle: fmt.Sprintf("%d of %d · Pick the version to keep. The other one is replaced everywhere.", min(dialog.index+1, len(dialog.list)), len(dialog.list)),
		Width:    dialogWidth,
		Body:     func(gtx Context) Dimensions { return dialog.body(ui, gtx, current) },
		Footer: kit.Buttons(
			func(gtx Context) Dimensions { return ui.Button(gtx, &dialog.later, kit.Ghost, nil, "Decide later") },
			func(gtx Context) Dimensions {
				return ui.Button(gtx, &dialog.mine, kit.Secondary, icons.Check, "Keep this computer's")
			},
			func(gtx Context) Dimensions {
				return ui.Button(gtx, &dialog.theirs, kit.Primary, icons.Check, "Use "+device+"'s")
			},
		),
	})
}

func (dialog *Dialog) choose(useRemote bool) {
	if dialog.done != nil || dialog.index >= len(dialog.list) {
		return
	}

	dialog.choices[dialog.list[dialog.index].Key()] = useRemote
	dialog.index++

	if dialog.index < len(dialog.list) {
		return
	}

	host, choices := dialog.host, dialog.choices
	done := make(chan error, 1)
	dialog.done, dialog.message = done, ""

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), resolveTimeout)
		defer cancel()
		_, err := host.CloudSync().Resolve(ctx, choices)
		done <- err
		host.Invalidate()
	}()
}

func (dialog *Dialog) poll() bool {
	if dialog.done == nil {
		return false
	}

	select {
	case err := <-dialog.done:
		dialog.done = nil

		if err == nil {
			dialog.host.Toasts().Success("Sync conflicts resolved", "Every computer now has the versions you picked.")
			return true
		}

		dialog.index = len(dialog.list) - 1
		dialog.message = err.Error()
	default:
	}

	return false
}

func (dialog *Dialog) body(ui *kit.Kit, gtx Context, conflict cloudsync.Conflict) Dimensions {
	th := ui.Th
	fields := conflict.Fields()
	heading := kindNames[conflict.Kind] + " · " + conflict.Title

	if dialog.done != nil {
		heading = "Saving your choices…"
	}

	children := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Weight: font.SemiBold, MaxLines: 1}, heading)
		}),
		layout.Rigid(kit.Gap(12)),
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, func(gtx Context) Dimensions {
					return dialog.column(ui, gtx, thisComputer, conflict.LocalDeleted(), fields, false)
				}),
				layout.Rigid(func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(gtx.Dp(columnGap), 0)} }),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return dialog.column(ui, gtx, conflict.Device, conflict.RemoteDeleted(), fields, true)
				}),
			)
		}),
	}

	if dialog.message != "" {
		children = append(children,
			layout.Rigid(kit.Gap(12)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Color: th.Danger, MaxLines: 3}, dialog.message)
			}),
		)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (dialog *Dialog) column(ui *kit.Kit, gtx Context, title string, deleted bool, fields []cloudsync.FieldChange, remote bool) Dimensions {
	th := ui.Th
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, Weight: font.SemiBold, MaxLines: 1}, title)
		}),
		layout.Rigid(kit.Gap(10)),
	}

	if deleted {
		rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Color: th.Danger}, "Deleted here")
		}))
	}

	for _, field := range fields {
		if deleted {
			break
		}

		value := field.Local

		if remote {
			value = field.Remote
		}

		rows = append(rows,
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 1}, field.Name)
			}),
			layout.Rigid(kit.Gap(2)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Mono: !field.Secret, MaxLines: maxValueLines}, shown(field, value))
			}),
			layout.Rigid(kit.Gap(10)),
		)
	}

	return card(ui, gtx, func(gtx Context) Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func shown(field cloudsync.FieldChange, value string) string {
	switch {
	case value == "":
		return emptyValue
	case field.Secret:
		return hiddenSecret
	}

	return value
}

func card(ui *kit.Kit, gtx Context, content layout.Widget) Dimensions {
	th := ui.Th
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	record := op.Record(gtx.Ops)
	dims := layout.UniformInset(cardPadding).Layout(gtx, content)
	call := record.Stop()
	bounds := image.Rectangle{Max: dims.Size}
	radius := gtx.Dp(th.Radius)
	kit.RRect(gtx, bounds, radius, th.Panel)
	defer clip.UniformRRect(bounds, radius).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return dims
}
