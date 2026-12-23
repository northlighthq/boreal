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
	seen  map[string]bool
	anims map[string]*Anim
	ready bool
}

func (e *Entrance) Ready() {
	e.ready = true
}

func (e *Entrance) Layout(gtx C, key string, content W) D {
	if e.seen == nil {
		e.seen, e.anims = map[string]bool{}, map[string]*Anim{}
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
	macro := op.Record(gtx.Ops)
	dims := content(gtx)
	call := macro.Stop()
	height := int(float32(dims.Size.Y) * shown)
	defer clip.Rect{Max: image.Pt(dims.Size.X, height)}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	call.Add(gtx.Ops)
	return D{Size: image.Pt(dims.Size.X, height)}
}
