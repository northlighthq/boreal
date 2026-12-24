package desktop

import (
	"sync/atomic"
	"time"
)

const (
	visibleOutputEvery = 10 * time.Millisecond
	hiddenOutputEvery  = 500 * time.Millisecond
)

type frameClock struct {
	number  atomic.Uint64
	started atomic.Int64
	visible redrawLimit
	hidden  redrawLimit
}

type redrawLimit struct {
	waiting atomic.Bool
}

func (c *frameClock) begin(now time.Time) {
	c.number.Add(1)
	c.started.Store(now.UnixNano())
}

func (c *frameClock) recentlyShown(shownAt uint64) bool {
	return shownAt+1 >= c.number.Load()
}

func (c *frameClock) untilDue(now time.Time, every time.Duration) time.Duration {
	return every - now.Sub(time.Unix(0, c.started.Load()))
}

func (l *redrawLimit) request(wait time.Duration, redraw func()) {
	if wait <= 0 {
		redraw()
		return
	}

	if l.waiting.Swap(true) {
		return
	}

	time.AfterFunc(wait, func() {
		l.waiting.Store(false)
		redraw()
	})
}

func (a *App) redrawOnOutput(shownAt *atomic.Uint64) func() {
	return func() {
		if a.frames.recentlyShown(shownAt.Load()) {
			a.frames.visible.request(a.frames.untilDue(time.Now(), visibleOutputEvery), a.Invalidate)
			return
		}

		a.frames.hidden.request(a.frames.untilDue(time.Now(), hiddenOutputEvery), a.Invalidate)
	}
}

func (a *App) markShown(pane *Pane) {
	if pane.shownAt != nil {
		pane.shownAt.Store(a.frames.number.Load())
	}
}
