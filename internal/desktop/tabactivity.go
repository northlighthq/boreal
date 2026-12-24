package desktop

import (
	"time"

	"github.com/northlighthq/windgate/internal/common/kit"
)

func (tab *Tab) lastOutput() time.Time {
	var last time.Time

	for _, pane := range tab.root.panes(nil) {
		if at := pane.sess.LastOutput(); at.After(last) {
			last = at
		}
	}

	return last
}

func (tab *Tab) unread() bool {
	return tab.lastOutput().After(tab.seen)
}

func (app *App) markSeenTabs(now time.Time) {
	for index, tab := range app.ws.tabs {
		if index == app.ws.active || !app.settings.TabActivity {
			tab.seen = now
		}
	}
}

func (chrome *chrome) tabUnread(app *App, gtx Context, tab *Tab) float32 {
	return app.kit.Animated(gtx, kit.Key(&tab.seen, 0), kit.B2F(tab.unread()), kit.Normal)
}
