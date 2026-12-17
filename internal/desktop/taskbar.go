package desktop

import (
	"cmp"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/northlighthq/boreal/internal/core/config"
	"github.com/northlighthq/boreal/internal/core/launch"
	"github.com/northlighthq/boreal/internal/core/privacy"
	"github.com/northlighthq/boreal/internal/core/vault"
	"github.com/northlighthq/boreal/internal/platform/jumplist"
)

const (
	taskbarHosts     = 6
	taskbarSFTP      = 3
	taskbarFile      = "taskbar.json"
	taskbarCloseWait = 2 * time.Second
)

type taskbarState struct {
	revision  uint64
	locked    bool
	canLock   bool
	hideAddrs bool
	showHosts bool
}

type taskbarContent struct {
	hosts     []vault.Host
	canLock   bool
	hideAddrs bool
}

type taskbar struct {
	state   taskbarState
	updates chan taskbarContent
	done    chan struct{}
}

func (a *App) startTaskbar() {
	if !jumplist.Supported {
		return
	}

	a.taskbar.updates = make(chan taskbarContent, 1)
	a.taskbar.done = make(chan struct{})
	go publishTaskbar(a.taskbar.updates, a.taskbar.done)
}

func (a *App) syncTaskbar() {
	if a.taskbar.updates == nil {
		return
	}

	locked := a.vault.Locked()
	state := taskbarState{
		revision:  a.vault.Revision(),
		locked:    locked,
		canLock:   !locked && a.CanLock(),
		hideAddrs: a.settings.HideAddresses,
		showHosts: !locked && a.settings.TaskbarHosts,
	}

	if state == a.taskbar.state {
		return
	}

	a.taskbar.state = state
	a.taskbar.send(a.taskbarContent(state.showHosts, state.canLock))
}

func (a *App) stopTaskbar() {
	if a.taskbar.updates == nil {
		return
	}

	showHosts := a.settings.TaskbarHosts && !a.vault.Locked() && a.vault.OSUnlock()
	a.taskbar.send(a.taskbarContent(showHosts, false))
	close(a.taskbar.updates)

	select {
	case <-a.taskbar.done:
	case <-time.After(taskbarCloseWait):
	}
}

func (a *App) taskbarContent(showHosts, canLock bool) taskbarContent {
	content := taskbarContent{canLock: canLock, hideAddrs: a.settings.HideAddresses}

	if showHosts {
		content.hosts = a.vault.Snapshot().Hosts
	}

	return content
}

func (t *taskbar) send(content taskbarContent) {
	select {
	case <-t.updates:
	default:
	}

	t.updates <- content
}

func publishTaskbar(updates <-chan taskbarContent, done chan<- struct{}) {
	defer close(done)

	hidden := loadHiddenItems()
	published := map[string]time.Time{}

	for content := range updates {
		menu, used := taskbarMenu(content, hidden)
		removed, err := jumplist.Set(menu)

		if err != nil {
			log.Printf("taskbar: %v", err)
			continue
		}

		if len(removed) > 0 {
			hideItems(hidden, published, removed)
			menu, used = taskbarMenu(content, hidden)

			if _, err := jumplist.Set(menu); err != nil {
				log.Printf("taskbar: %v", err)
			}
		}

		published = used
	}
}

func hideItems(hidden, published map[string]time.Time, removed []string) {
	for _, args := range removed {
		lastUsed, ok := published[args]

		if !ok {
			lastUsed = time.Now()
		}

		hidden[args] = lastUsed
	}

	saveHiddenItems(hidden)
}

func taskbarMenu(content taskbarContent, hidden map[string]time.Time) (jumplist.Menu, map[string]time.Time) {
	hosts := slices.DeleteFunc(slices.Clone(content.hosts), func(host vault.Host) bool { return host.LastUsed.IsZero() })
	slices.SortStableFunc(hosts, func(first, second vault.Host) int {
		return cmp.Or(second.LastUsed.Compare(first.LastUsed), cmp.Compare(first.Title(), second.Title()))
	})

	used := map[string]time.Time{}

	recent := func(flag string, limit int) []jumplist.Item {
		var items []jumplist.Item

		for _, host := range hosts {
			args := flag + " " + host.ID

			if removedAt, ok := hidden[args]; ok && !host.LastUsed.After(removedAt) {
				continue
			}

			title := host.Title()

			if content.hideAddrs {
				title = privacy.RedactIPs(title)
			}

			items = append(items, jumplist.Item{Title: title, Args: args})
			used[args] = host.LastUsed

			if len(items) == limit {
				break
			}
		}

		return items
	}

	menu := jumplist.Menu{
		Categories: []jumplist.Category{
			{Title: "Recent hosts", Items: recent(launch.FlagHost, taskbarHosts)},
			{Title: "Files over SFTP", Items: recent(launch.FlagSFTP, taskbarSFTP)},
		},
		Tasks: []jumplist.Item{
			{Title: "New terminal", Args: launch.FlagTerminal},
			{Title: "New host", Args: launch.FlagNewHost},
			{Title: "Search hosts and commands", Args: launch.FlagSearch},
		},
	}

	if content.canLock {
		menu.Tasks = append(menu.Tasks, jumplist.Item{Title: "Lock Boreal", Args: launch.FlagLock})
	}

	return menu, used
}

func loadHiddenItems() map[string]time.Time {
	hidden := map[string]time.Time{}
	dir, err := config.Dir()

	if err != nil {
		return hidden
	}

	raw, err := os.ReadFile(filepath.Join(dir, taskbarFile))

	if err != nil {
		return hidden
	}

	if json.Unmarshal(raw, &hidden) != nil || hidden == nil {
		return map[string]time.Time{}
	}

	return hidden
}

func saveHiddenItems(hidden map[string]time.Time) {
	dir, err := config.Dir()

	if err != nil {
		return
	}

	raw, err := json.Marshal(hidden)

	if err != nil {
		return
	}

	if err := config.WriteAtomic(filepath.Join(dir, taskbarFile), raw); err != nil {
		log.Printf("taskbar: save: %v", err)
	}
}
