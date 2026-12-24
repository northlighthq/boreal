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

func (clock *frameClock) begin(now time.Time) {
	clock.number.Add(1)
	clock.started.Store(now.UnixNano())
}

func (clock *frameClock) recentlyShown(shownAt uint64) bool {
	return shownAt+1 >= clock.number.Load()
}

func (clock *frameClock) untilDue(now time.Time, every time.Duration) time.Duration {
	return every - now.Sub(time.Unix(0, clock.started.Load()))
}

func (limit *redrawLimit) request(wait time.Duration, redraw func()) {
	if wait <= 0 {
		redraw()
		return
	}

	if limit.waiting.Swap(true) {
		return
	}

	time.AfterFunc(wait, func() {
		limit.waiting.Store(false)
		redraw()
	})
}

func (app *App) redrawOnOutput(shownAt *atomic.Uint64) func() {
	return func() {
		if app.frames.recentlyShown(shownAt.Load()) {
			app.frames.visible.request(app.frames.untilDue(time.Now(), visibleOutputEvery), app.Invalidate)
			return
		}

		app.frames.hidden.request(app.frames.untilDue(time.Now(), hiddenOutputEvery), app.Invalidate)
	}
}

func (app *App) markShown(pane *Pane) {
	if pane.shownAt != nil {
		pane.shownAt.Store(app.frames.number.Load())
	}
}
