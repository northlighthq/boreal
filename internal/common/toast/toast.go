package toast

import (
	"image"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
)

const (
	toastLife  = 5 * time.Second
	toastWidth = unit.Dp(360)
	maxToasts  = 4
	keyAction  = 0xf0
)

type toastKind uint8

const (
	toastInfo toastKind = iota
	toastSuccess
	toastError
	toastNotice
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const toastExit = 260 * time.Millisecond

type toast struct {
	kind    toastKind
	title   string
	message string
	born    time.Time
	close   widget.Clickable
	act     widget.Clickable
	label   string
	action  func()
	appear  kit.Anim
	leaving bool
	gone    bool
}

type Stack struct {
	mu       sync.Mutex
	items    []*toast
	onChange func()
}

func (stack *Stack) push(it *toast) {
	stack.mu.Lock()
	it.born = time.Now()
	it.appear.Set(0)
	stack.items = append(stack.items, it)

	if len(stack.items) > maxToasts {
		stack.items = stack.items[len(stack.items)-maxToasts:]
	}

	changed := stack.onChange
	stack.mu.Unlock()

	if changed != nil {
		changed()
	}
}

func (stack *Stack) Info(title, msg string) {
	stack.push(&toast{kind: toastInfo, title: title, message: msg})
}

func (stack *Stack) Notice(title, msg, label string, fn func()) {
	stack.push(&toast{kind: toastNotice, title: title, message: msg, label: label, action: fn})
}

func (stack *Stack) Success(title, msg string) {
	stack.push(&toast{kind: toastSuccess, title: title, message: msg})
}

func (stack *Stack) Error(title, msg string) {
	stack.push(&toast{kind: toastError, title: title, message: msg})
}

func (stack *Stack) SuccessAction(title, msg, label string, fn func()) {
	stack.push(&toast{kind: toastSuccess, title: title, message: msg, label: label, action: fn})
}

func (stack *Stack) ErrorAction(title, msg, label string, fn func()) {
	stack.push(&toast{kind: toastError, title: title, message: msg, label: label, action: fn})
}

func (stack *Stack) Layout(gtx Context, ui *kit.Kit, lift int) {
	stack.mu.Lock()
	now := time.Now()
	var live []*toast

	for _, it := range stack.items {
		if it.act.Clicked(gtx) {
			go it.action()
			it.leaving = true
		}

		if it.close.Clicked(gtx) || now.Sub(it.born) >= it.life() {
			it.leaving = true
		}

		if !it.gone {
			live = append(live, it)
		}
	}

	stack.items = live
	items := append([]*toast(nil), live...)
	stack.mu.Unlock()

	if len(items) == 0 {
		return
	}

	next := time.Time{}

	for _, it := range items {
		if at := it.born.Add(it.life()); !it.leaving && (next.IsZero() || at.Before(next)) {
			next = at
		}
	}

	if !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}

	th := ui.Th
	size := gtx.Constraints.Max
	width := gtx.Dp(toastWidth)
	y := size.Y - gtx.Dp(th.StatusHeight) - gtx.Dp(12) - lift

	for index := len(items) - 1; index >= 0; index-- {
		it := items[index]

		rec := op.Record(gtx.Ops)
		nested := gtx
		nested.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, size.Y)}
		dims := layout.Inset{Top: 10, Bottom: 12, Left: 12, Right: 8}.Layout(nested, func(gtx Context) Dimensions {
			return it.layout(gtx, ui)
		})
		call := rec.Stop()

		ap := it.appear.Animate(gtx, 1, kit.Slow)

		if it.leaving {
			ap = it.appear.Leave(gtx, 0, toastExit)
		}

		if it.leaving && ap <= 0 {
			it.gone = true
			gtx.Execute(op.InvalidateCmd{})
			continue
		}

		x := size.X - width - gtx.Dp(16) + int(float32(gtx.Dp(40))*(1-ap))
		off := op.Offset(image.Pt(x, y-dims.Size.Y)).Push(gtx.Ops)
		opacity := paint.PushOpacity(gtx.Ops, ap)
		ui.SurfaceRect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(12), th.Popup, true)
		call.Add(gtx.Ops)
		opacity.Pop()
		off.Pop()
		y -= int(float32(dims.Size.Y+gtx.Dp(8)) * ap)
	}
}

func (it *toast) layout(gtx Context, ui *kit.Kit) Dimensions {
	th := ui.Th
	ic, col := icons.Info, th.TextMuted

	switch it.kind {
	case toastSuccess:
		ic, col = icons.Check, th.Success
	case toastError:
		ic, col = icons.Error, th.Danger
	case toastNotice:
		ic, col = icons.LucideBell, th.Accent
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions { return ic.Layout(gtx, 16, col) }),
				layout.Rigid(kit.Gap(8)),
				layout.Flexed(1, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, it.title)
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					if it.action == nil {
						return Dimensions{}
					}

					return layout.Inset{Left: 12, Right: 4}.Layout(gtx, func(gtx Context) Dimensions { return it.actionLink(gtx, ui) })
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &it.close, icons.Close, false, 22, 14, th.TextMuted)
				}),
			)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if it.message == "" {
				return Dimensions{}
			}

			if it.kind == toastNotice {
				return layout.Inset{Top: 8, Right: 4}.Layout(gtx, func(gtx Context) Dimensions { return it.line(gtx, ui) })
			}

			return layout.Inset{Top: 2, Left: 24, Right: 26}.Layout(gtx, func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Color: th.TextMuted, Size: th.TextSizeSmall, MaxLines: 3}, it.message)
			})
		}),
	)
}

func (it *toast) actionLink(gtx Context, ui *kit.Kit) Dimensions {
	th := ui.Th
	hover := ui.Hover(gtx, kit.Key(&it.act, keyAction), it.act.Hovered())

	return it.act.Layout(gtx, func(gtx Context) Dimensions {
		tint := kit.Lerp(th.Accent, th.Text, hover)
		dims := ui.Label(gtx, kit.TextStyle{Color: tint, Weight: font.Medium, Size: th.TextSizeSmall}, it.label)
		kit.Cursor(gtx, dims.Size, pointer.CursorPointer)
		return dims
	})
}

func (it *toast) line(gtx Context, ui *kit.Kit) Dimensions {
	th := ui.Th
	gtx.Constraints.Min.X = gtx.Constraints.Max.X

	rec := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 7, Bottom: 7, Left: 10, Right: 10}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Color: th.Foreground, Size: th.TextSizeSmall, MaxLines: 2, Mono: true}, it.message)
	})
	call := rec.Stop()

	bounds := image.Rectangle{Max: dims.Size}
	area := clip.UniformRRect(bounds, gtx.Dp(6)).Push(gtx.Ops)
	kit.Rect(gtx, bounds, th.Background)
	area.Pop()
	call.Add(gtx.Ops)
	return dims
}

func (stack *Stack) OnChange(fn func()) {
	stack.mu.Lock()
	stack.onChange = fn
	stack.mu.Unlock()
}

func (it *toast) life() time.Duration {
	if it.action != nil {
		return 2 * toastLife
	}

	return toastLife
}
