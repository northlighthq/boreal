package kit

import (
	"image"
	"time"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

const entranceDuration = 260 * time.Millisecond

type Entrance struct {
	seen      map[string]bool
	anims     map[string]*Anim
	leaving   map[string]*Anim
	ghosts    map[string]ghost
	prev      []string
	prevOrder []string
	lastItems map[string]any
	ready     bool
}

type ghost struct {
	item  any
	after string
}

func (entrance *Entrance) Ready() {
	entrance.ready = true
}

func (entrance *Entrance) init() {
	if entrance.seen != nil {
		return
	}

	entrance.seen, entrance.anims = map[string]bool{}, map[string]*Anim{}
	entrance.leaving, entrance.ghosts = map[string]*Anim{}, map[string]ghost{}
}

func Track[T any](entrance *Entrance, items []T, key func(T) string) []T {
	return TrackGone(entrance, items, key, nil)
}

func TrackGone[T any](entrance *Entrance, items []T, key func(T) string, gone func(T) bool) []T {
	entrance.init()
	current := make(map[string]bool, len(items))
	keys := make([]string, len(items))

	for index, item := range items {
		keys[index] = key(item)
		current[keys[index]] = true
	}

	if entrance.ready && entrance.lastItems != nil {
		for index, key := range entrance.prev {
			if current[key] || entrance.leaving[key] != nil {
				continue
			}

			old, ok := entrance.lastItems[key].(T)

			if ok && (gone == nil || gone(old)) {
				anim := &Anim{}
				anim.Set(1)
				entrance.leaving[key] = anim
				after := ""

				if index > 0 {
					after = entrance.prev[index-1]
				}

				entrance.ghosts[key] = ghost{item: old, after: after}
			}
		}
	}

	for key := range entrance.leaving {
		if current[key] {
			delete(entrance.leaving, key)
			delete(entrance.ghosts, key)
		}
	}

	entrance.prev = keys

	if len(entrance.ghosts) == 0 {
		entrance.prevOrder = keys
	}

	entrance.lastItems = make(map[string]any, len(items))

	for index, item := range items {
		entrance.lastItems[keys[index]] = item
	}

	if len(entrance.ghosts) == 0 {
		return items
	}

	merged := append([]T(nil), items...)
	order := append([]string(nil), keys...)

	for _, key := range entrance.prevOrder {
		ghost, pending := entrance.ghosts[key]
		item, ok := ghost.item.(T)

		if !pending || !ok {
			continue
		}

		at := 0

		for index, existing := range order {
			if existing == ghost.after {
				at = index + 1
			}
		}

		merged = append(merged[:at], append([]T{item}, merged[at:]...)...)
		order = append(order[:at], append([]string{key}, order[at:]...)...)
		entrance.lastItems[key] = item
	}

	entrance.prevOrder = order
	return merged
}

func (entrance *Entrance) Skip(key string) {
	entrance.init()
	entrance.seen[key] = true
}

func (entrance *Entrance) Layout(gtx Context, key string, content Widget) Dimensions {
	entrance.init()

	if anim := entrance.leaving[key]; anim != nil {
		shown := anim.Animate(gtx, 0, entranceDuration)

		if shown <= 0 {
			delete(entrance.leaving, key)
			delete(entrance.ghosts, key)
			return Dimensions{}
		}

		gtx.Execute(op.InvalidateCmd{})
		return entrance.partial(gtx.Disabled(), shown, content)
	}

	if !entrance.seen[key] {
		entrance.seen[key] = true

		if entrance.ready {
			anim := &Anim{}
			anim.Set(0)
			entrance.anims[key] = anim
		}
	}

	anim := entrance.anims[key]

	if anim == nil {
		return content(gtx)
	}

	shown := anim.Animate(gtx, 1, entranceDuration)

	if shown >= 1 {
		delete(entrance.anims, key)
		return content(gtx)
	}

	gtx.Execute(op.InvalidateCmd{})
	return entrance.partial(gtx, shown, content)
}

func (entrance *Entrance) partial(gtx Context, shown float32, content Widget) Dimensions {
	macro := op.Record(gtx.Ops)
	dims := content(gtx)
	call := macro.Stop()
	height := int(float32(dims.Size.Y) * shown)
	defer clip.Rect{Max: image.Pt(dims.Size.X, height)}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	call.Add(gtx.Ops)
	return Dimensions{Size: image.Pt(dims.Size.X, height)}
}
