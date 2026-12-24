package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/northlighthq/windgate/internal/core/config"
)

const sessionFile = "tabs.json"

type savedNode struct {
	Origin   *origin    `json:"origin,omitempty"`
	Vertical bool       `json:"vertical,omitempty"`
	Ratio    float32    `json:"ratio,omitempty"`
	A        *savedNode `json:"a,omitempty"`
	B        *savedNode `json:"b,omitempty"`
}

type savedTab struct {
	Name string     `json:"name,omitempty"`
	Root *savedNode `json:"root"`
}

type savedTabs struct {
	Tabs    []savedTab `json:"tabs"`
	Active  int        `json:"active"`
	Tunnels []string   `json:"tunnels,omitempty"`
}

func sessionPath() (string, error) {
	dir, err := config.Dir()

	if err != nil {
		return "", err
	}

	return filepath.Join(dir, sessionFile), nil
}

func saveNode(node *node) *savedNode {
	if node == nil {
		return nil
	}

	if node.leaf() {
		if node.pane.origin.empty() {
			return nil
		}

		origin := node.pane.origin
		origin.Dir = node.pane.sess.Dir()
		return &savedNode{Origin: &origin}
	}

	first, second := saveNode(node.first), saveNode(node.second)

	switch {
	case first == nil:
		return second
	case second == nil:
		return first
	}

	return &savedNode{Vertical: node.vertical, Ratio: node.ratio, A: first, B: second}
}

func (app *App) saveTabs() {
	if path, err := sessionPath(); err == nil {
		app.saveTabsTo(path)
	}
}

func (app *App) saveTabsTo(path string) {

	if !app.settings.RestoreTabs {
		os.Remove(path)
		return
	}

	var saved savedTabs

	for index, tab := range app.ws.tabs {
		if tab.closing {
			continue
		}

		root := saveNode(tab.root)

		if root == nil {
			continue
		}

		if index == app.ws.active {
			saved.Active = len(saved.Tabs)
		}

		saved.Tabs = append(saved.Tabs, savedTab{Name: tab.name, Root: root})
	}

	saved.Tunnels = app.tunnels.Running()
	raw, err := json.MarshalIndent(saved, "", "  ")

	if err == nil {
		config.WriteAtomic(path, raw)
	}
}

func (app *App) restoreNode(savedNode *savedNode) *node {
	if savedNode == nil {
		return nil
	}

	if savedNode.Origin != nil {
		pane, ok := app.paneFrom(*savedNode.Origin)

		if !ok {
			return nil
		}

		return &node{pane: pane}
	}

	first, second := app.restoreNode(savedNode.A), app.restoreNode(savedNode.B)

	switch {
	case first == nil:
		return second
	case second == nil:
		return first
	}

	ratio := savedNode.Ratio

	if ratio <= 0 || ratio >= 1 {
		ratio = 0.5
	}

	return &node{vertical: savedNode.Vertical, ratio: ratio, first: first, second: second}
}

func (app *App) restoreTabs() {
	if app.restored || app.vault.Locked() {
		return
	}

	app.restored = true

	if !app.settings.RestoreTabs {
		return
	}

	if path, err := sessionPath(); err == nil {
		app.restoreTabsFrom(path)
	}
}

func (app *App) restoreTabsFrom(path string) {
	raw, err := os.ReadFile(path)

	if err != nil {
		return
	}

	var saved savedTabs

	if json.Unmarshal(raw, &saved) != nil {
		return
	}

	for _, st := range saved.Tabs {
		root := app.restoreNode(st.Root)

		if root == nil {
			continue
		}

		panes := root.panes(nil)
		tab := &Tab{root: root, active: panes[0], name: st.Name}
		tab.appear.Set(0)
		app.ws.tabs = append(app.ws.tabs, tab)
	}

	if len(app.ws.tabs) > 0 {
		app.ws.active = min(max(saved.Active, 0), len(app.ws.tabs)-1)
		app.ws.focusActive()
	}

	app.restoreTunnels(saved.Tunnels)
}

func (app *App) restoreTunnels(ids []string) {
	if len(ids) == 0 {
		return
	}

	want := map[string]struct{}{}

	for _, id := range ids {
		want[id] = struct{}{}
	}

	for _, forward := range app.vault.Snapshot().Forwards {
		if _, ok := want[forward.ID]; ok {
			app.tunnels.Start(forward)
		}
	}
}
