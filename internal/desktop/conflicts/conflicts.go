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
	C = layout.Context
	D = layout.Dimensions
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

func (d *Dialog) Layout(gtx C) bool {
	k := d.host.Kit()

	if closed := d.poll(); closed {
		return true
	}

	if d.later.Clicked(gtx) && d.done == nil {
		return true
	}

	if d.mine.Clicked(gtx) {
		d.choose(false)
	}

	if d.theirs.Clicked(gtx) {
		d.choose(true)
	}

	current := d.list[min(d.index, len(d.list)-1)]
	device := current.Device

	return k.Dialog(gtx, &d.dialog, kit.DialogOpts{
		Title:    "Changed on two computers",
		Subtitle: fmt.Sprintf("%d of %d · Pick the version to keep. The other one is replaced everywhere.", min(d.index+1, len(d.list)), len(d.list)),
		Width:    dialogWidth,
		Body:     func(gtx C) D { return d.body(k, gtx, current) },
		Footer: kit.Buttons(
			func(gtx C) D { return k.Button(gtx, &d.later, kit.Ghost, nil, "Decide later") },
			func(gtx C) D { return k.Button(gtx, &d.mine, kit.Secondary, icons.Check, "Keep this computer's") },
			func(gtx C) D { return k.Button(gtx, &d.theirs, kit.Primary, icons.Check, "Use "+device+"'s") },
		),
	})
}

func (d *Dialog) choose(useRemote bool) {
	if d.done != nil || d.index >= len(d.list) {
		return
	}

	d.choices[d.list[d.index].Key()] = useRemote
	d.index++

	if d.index < len(d.list) {
		return
	}

	host, choices := d.host, d.choices
	done := make(chan error, 1)
	d.done, d.message = done, ""

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), resolveTimeout)
		defer cancel()
		_, err := host.CloudSync().Resolve(ctx, choices)
		done <- err
		host.Invalidate()
	}()
}

func (d *Dialog) poll() bool {
	if d.done == nil {
		return false
	}

	select {
	case err := <-d.done:
		d.done = nil

		if err == nil {
			d.host.Toasts().Success("Sync conflicts resolved", "Every computer now has the versions you picked.")
			return true
		}

		d.index = len(d.list) - 1
		d.message = err.Error()
	default:
	}

	return false
}

func (d *Dialog) body(k *kit.Kit, gtx C, conflict cloudsync.Conflict) D {
	th := k.Th
	fields := conflict.Fields()
	heading := kindNames[conflict.Kind] + " · " + conflict.Title

	if d.done != nil {
		heading = "Saving your choices…"
	}

	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Weight: font.SemiBold, MaxLines: 1}, heading)
		}),
		layout.Rigid(kit.Gap(12)),
		layout.Rigid(func(gtx C) D {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return d.column(k, gtx, thisComputer, conflict.LocalDeleted(), fields, false)
				}),
				layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gtx.Dp(columnGap), 0)} }),
				layout.Flexed(1, func(gtx C) D {
					return d.column(k, gtx, conflict.Device, conflict.RemoteDeleted(), fields, true)
				}),
			)
		}),
	}

	if d.message != "" {
		children = append(children,
			layout.Rigid(kit.Gap(12)),
			layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Color: th.Danger, MaxLines: 3}, d.message) }),
		)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (d *Dialog) column(k *kit.Kit, gtx C, title string, deleted bool, fields []cloudsync.FieldChange, remote bool) D {
	th := k.Th
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, Weight: font.SemiBold, MaxLines: 1}, title)
		}),
		layout.Rigid(kit.Gap(10)),
	}

	if deleted {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Color: th.Danger}, "Deleted here")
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
			layout.Rigid(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 1}, field.Name)
			}),
			layout.Rigid(kit.Gap(2)),
			layout.Rigid(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Mono: !field.Secret, MaxLines: maxValueLines}, shown(field, value))
			}),
			layout.Rigid(kit.Gap(10)),
		)
	}

	return card(k, gtx, func(gtx C) D {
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

func card(k *kit.Kit, gtx C, content layout.Widget) D {
	th := k.Th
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
