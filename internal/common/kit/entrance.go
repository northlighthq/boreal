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

func (e *Entrance) Ready() {
	e.ready = true
}

func (e *Entrance) init() {
	if e.seen != nil {
		return
	}

	e.seen, e.anims = map[string]bool{}, map[string]*Anim{}
	e.leaving, e.ghosts = map[string]*Anim{}, map[string]ghost{}
}

func Track[T any](e *Entrance, items []T, key func(T) string) []T {
	return TrackGone(e, items, key, nil)
}

func TrackGone[T any](e *Entrance, items []T, key func(T) string, gone func(T) bool) []T {
	e.init()
	current := make(map[string]bool, len(items))
	keys := make([]string, len(items))

	for i, item := range items {
		keys[i] = key(item)
		current[keys[i]] = true
	}

	if e.ready && e.lastItems != nil {
		for i, k := range e.prev {
			if current[k] || e.leaving[k] != nil {
				continue
			}

			old, ok := e.lastItems[k].(T)

			if ok && (gone == nil || gone(old)) {
				anim := &Anim{}
				anim.Set(1)
				e.leaving[k] = anim
				after := ""

				if i > 0 {
					after = e.prev[i-1]
				}

				e.ghosts[k] = ghost{item: old, after: after}
			}
		}
	}

	for k := range e.leaving {
		if current[k] {
			delete(e.leaving, k)
			delete(e.ghosts, k)
		}
	}

	e.prev = keys

	if len(e.ghosts) == 0 {
		e.prevOrder = keys
	}

	e.lastItems = make(map[string]any, len(items))

	for i, item := range items {
		e.lastItems[keys[i]] = item
	}

	if len(e.ghosts) == 0 {
		return items
	}

	merged := append([]T(nil), items...)
	order := append([]string(nil), keys...)

	for _, k := range e.prevOrder {
		g, pending := e.ghosts[k]
		item, ok := g.item.(T)

		if !pending || !ok {
			continue
		}

		at := 0

		for i, existing := range order {
			if existing == g.after {
				at = i + 1
			}
		}

		merged = append(merged[:at], append([]T{item}, merged[at:]...)...)
		order = append(order[:at], append([]string{k}, order[at:]...)...)
		e.lastItems[k] = item
	}

	e.prevOrder = order
	return merged
}

func (e *Entrance) Skip(key string) {
	e.init()
	e.seen[key] = true
}

func (e *Entrance) Layout(gtx C, key string, content W) D {
	e.init()

	if anim := e.leaving[key]; anim != nil {
		shown := anim.Animate(gtx, 0, entranceDuration)

		if shown <= 0 {
			delete(e.leaving, key)
			delete(e.ghosts, key)
			return D{}
		}

		gtx.Execute(op.InvalidateCmd{})
		return e.partial(gtx.Disabled(), shown, content)
	}

	if !e.seen[key] {
		e.seen[key] = true

		if e.ready {
			anim := &Anim{}
			anim.Set(0)
			e.anims[key] = anim
		}
	}

	anim := e.anims[key]

	if anim == nil {
		return content(gtx)
	}

	shown := anim.Animate(gtx, 1, entranceDuration)

	if shown >= 1 {
		delete(e.anims, key)
		return content(gtx)
	}

	gtx.Execute(op.InvalidateCmd{})
	return e.partial(gtx, shown, content)
}

func (e *Entrance) partial(gtx C, shown float32, content W) D {
	macro := op.Record(gtx.Ops)
	dims := content(gtx)
	call := macro.Stop()
	height := int(float32(dims.Size.Y) * shown)
	defer clip.Rect{Max: image.Pt(dims.Size.X, height)}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	call.Add(gtx.Ops)
	return D{Size: image.Pt(dims.Size.X, height)}
}
