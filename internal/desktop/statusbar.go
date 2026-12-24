package desktop

import (
	"sync"
	"time"

	"github.com/northlighthq/windgate/internal/common/metrics"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/sshx"
)

const statsEvery = 3 * time.Second

type paneStats struct {
	mu      sync.Mutex
	st      sshx.Stats
	hist    metrics.History
	have    bool
	err     error
	running bool
	seen    time.Time
}

func (stats *paneStats) get() (sshx.Stats, metrics.History, bool, error) {
	stats.mu.Lock()
	defer stats.mu.Unlock()
	return stats.st, stats.hist.Clone(), stats.have, stats.err
}

func (app *App) watchStats(pane *Pane) {
	ps := &pane.stats
	ps.mu.Lock()
	ps.seen = time.Now()

	if ps.running {
		ps.mu.Unlock()
		return
	}

	ps.running = true
	ps.mu.Unlock()

	go func() {
		var sm sshx.Sampler

		for {
			client := pane.sess.Client()

			if client == nil {
				ps.stop()
				return
			}

			st, err := sm.Sample(client)
			ps.mu.Lock()

			if err == nil {
				ps.st, ps.have = st, true
				ps.hist.Push(st)
			}

			ps.err = err
			ps.mu.Unlock()
			app.Invalidate()

			if err == sshx.ErrNoStats {
				ps.stop()
				return
			}

			time.Sleep(statsEvery)

			if ps.stopIfHidden() {
				return
			}
		}
	}()
}

func (stats *paneStats) stop() {
	stats.mu.Lock()
	stats.running = false
	stats.mu.Unlock()
}

func (stats *paneStats) stopIfHidden() bool {
	stats.mu.Lock()
	defer stats.mu.Unlock()

	if time.Since(stats.seen) <= 2*statsEvery {
		return false
	}

	stats.running = false
	return true
}

func (chrome *chrome) statusBar(app *App, gtx Context) Dimensions {
	pane := app.ws.activePane()

	if pane == nil || pane.sess.Kind != session.SSH {
		return Dimensions{}
	}

	if st, _ := pane.sess.State(); st != session.Connected {
		return Dimensions{}
	}

	app.watchStats(pane)

	stats, hist, have, err := pane.stats.get()
	chrome.metrics.Lead = app.protectedLead(pane)
	chrome.metrics.Tail = app.tunnelTail(gtx, pane.sess.HostID)
	return chrome.metrics.Layout(gtx, app.kit, stats, hist, have, err)
}
