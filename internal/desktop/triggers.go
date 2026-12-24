package desktop

import (
	"regexp"
	"slices"
	"time"

	"github.com/northlighthq/vt"

	"github.com/northlighthq/windgate/internal/common/termview"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/platform/sound"
)

const (
	triggerCooldown = 3 * time.Second
	triggerLineMax  = 200
)

var triggerColors = map[string]vt.Color{
	vault.TriggerRed:     vt.Indexed(9),
	vault.TriggerYellow:  vt.Indexed(11),
	vault.TriggerGreen:   vt.Indexed(10),
	vault.TriggerBlue:    vt.Indexed(12),
	vault.TriggerMagenta: vt.Indexed(13),
	vault.TriggerCyan:    vt.Indexed(14),
}

type compiledTrigger struct {
	vault.Trigger
	re *regexp.Regexp
}

type triggerKey struct {
	pane *Pane
	id   string
}

func compileTriggers(list []vault.Trigger) []compiledTrigger {
	out := make([]compiledTrigger, 0, len(list))

	for _, trigger := range list {
		re, err := trigger.Compile()

		if err != nil {
			continue
		}

		out = append(out, compiledTrigger{Trigger: trigger, re: re})
	}

	return out
}

func triggerApplies(trigger vault.Trigger, pane *Pane) bool {
	switch trigger.HostID {
	case "":
		return true
	case vault.TriggerLocal:
		return pane.sess.Kind == session.Local
	}

	return pane.sess.Kind == session.SSH && pane.sess.HostID == trigger.HostID
}

func (app *App) applyTriggers() {
	list := app.vault.Snapshot().Triggers

	if slices.Equal(list, app.triggerSrc) {
		return
	}

	app.triggerSrc = list
	compiled := compileTriggers(list)

	app.mu.Lock()
	app.triggers = compiled
	app.mu.Unlock()

	for _, tab := range app.ws.tabs {
		for _, pane := range tab.root.panes(nil) {
			app.applyTriggersTo(pane)
		}
	}
}

func (app *App) applyTriggersTo(pane *Pane) {
	app.mu.Lock()
	list := app.triggers
	app.mu.Unlock()

	var rules []session.Rule
	var marks []termview.Mark

	for _, trigger := range list {
		if !triggerApplies(trigger.Trigger, pane) {
			continue
		}

		if trigger.Notify || trigger.Sound {
			rules = append(rules, session.Rule{ID: trigger.ID, Re: trigger.re})
		}

		if triggerColor, ok := triggerColors[trigger.Color]; ok {
			marks = append(marks, termview.Mark{Re: trigger.re, Color: triggerColor})
		}
	}

	pane.sess.SetTriggers(rules, func(rule session.Rule, line string) { app.fireTrigger(pane, rule.ID, line) })
	pane.view.SetMarks(marks)
}

func (app *App) fireTrigger(pane *Pane, id, line string) {
	trigger, ok := app.claimTrigger(pane, id, time.Now())

	if !ok {
		return
	}

	if trigger.Sound {
		sound.Play()
	}

	if !trigger.Notify {
		return
	}

	if redactor := app.redactor(); redactor != nil {
		line = redactor(line)
	}

	if runes := []rune(line); len(runes) > triggerLineMax {
		line = string(runes[:triggerLineMax]) + "…"
	}

	app.toasts.Notice(pane.sess.Title(), line, "Show", func() {
		app.mu.Lock()
		app.revealing = pane
		app.mu.Unlock()
		app.Invalidate()
	})
}

func (app *App) revealPending() {
	app.mu.Lock()
	pane := app.revealing
	app.revealing = nil
	app.mu.Unlock()

	if pane == nil || app.ws.tabOf(pane) == nil {
		return
	}

	app.focusPane(pane)
	app.ws.show(app.ws.active)
}

func (app *App) claimTrigger(pane *Pane, id string, now time.Time) (vault.Trigger, bool) {
	app.mu.Lock()
	defer app.mu.Unlock()

	for triggerKey, at := range app.triggerFired {
		if now.Sub(at) >= triggerCooldown {
			delete(app.triggerFired, triggerKey)
		}
	}

	key := triggerKey{pane: pane, id: id}

	if _, ok := app.triggerFired[key]; ok {
		return vault.Trigger{}, false
	}

	for _, trigger := range app.triggers {
		if trigger.ID != id {
			continue
		}

		if app.triggerFired == nil {
			app.triggerFired = map[triggerKey]time.Time{}
		}

		app.triggerFired[key] = now
		return trigger.Trigger, true
	}

	return vault.Trigger{}, false
}
