package desktop

import (
	"cmp"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/launch"
	"github.com/northlighthq/windgate/internal/core/privacy"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/jumplist"
)

const (
	taskbarHosts     = 6
	taskbarSFTP      = 3
	taskbarFile      = "taskbar.json"
	taskbarCloseWait = 2 * time.Second
	taskbarThemePoll = 10 * time.Second
)

type taskbarState struct {
	revision  uint64
	locked    bool
	canLock   bool
	hideAddrs bool
	showHosts bool
	hostIcons string
	iconTint  string
}

type taskbarContent struct {
	hosts    []vault.Host
	canLock  bool
	settings config.Settings
}

type taskbar struct {
	state   taskbarState
	updates chan taskbarContent
	done    chan struct{}
}

func (app *App) startTaskbar() {
	if !jumplist.Supported {
		return
	}

	app.taskbar.updates = make(chan taskbarContent, 1)
	app.taskbar.done = make(chan struct{})
	go publishTaskbar(app.taskbar.updates, app.taskbar.done)
}

func (app *App) syncTaskbar() {
	if app.taskbar.updates == nil {
		return
	}

	locked := app.vault.Locked()
	state := taskbarState{
		revision:  app.vault.Revision(),
		locked:    locked,
		canLock:   !locked && app.CanLock(),
		hideAddrs: app.settings.HideAddresses,
		showHosts: !locked && app.settings.TaskbarHosts,
		hostIcons: app.settings.HostIcons,
		iconTint:  app.settings.HostIconTint,
	}

	if state == app.taskbar.state {
		return
	}

	app.taskbar.state = state
	app.taskbar.send(app.taskbarContent(state.showHosts, state.canLock))
}

func (app *App) stopTaskbar() {
	if app.taskbar.updates == nil {
		return
	}

	showHosts := app.settings.TaskbarHosts && !app.vault.Locked() && app.vault.OSUnlock()
	app.taskbar.send(app.taskbarContent(showHosts, false))
	close(app.taskbar.updates)

	select {
	case <-app.taskbar.done:
	case <-time.After(taskbarCloseWait):
	}
}

func (app *App) taskbarContent(showHosts, canLock bool) taskbarContent {
	content := taskbarContent{canLock: canLock, settings: app.settings}

	if showHosts {
		content.hosts = app.vault.Snapshot().Hosts
	}

	return content
}

func (taskbar *taskbar) send(content taskbarContent) {
	select {
	case <-taskbar.updates:
	default:
	}

	taskbar.updates <- content
}

func publishTaskbar(updates <-chan taskbarContent, done chan<- struct{}) {
	defer close(done)

	theme := time.NewTicker(taskbarThemePoll)
	defer theme.Stop()

	var content taskbarContent
	var ready bool

	publisher := taskbarPublisher{hidden: loadHiddenItems(), icons: taskbarIcons{light: jumplist.LightTheme()}}

	for {
		select {
		case next, ok := <-updates:
			if !ok {
				return
			}

			content, ready = next, true
		case <-theme.C:
			light := jumplist.LightTheme()

			if !ready || light == publisher.icons.light {
				continue
			}

			publisher.icons.light = light
		}

		publisher.publish(content)
	}
}

type taskbarPublisher struct {
	hidden    map[string]time.Time
	published map[string]time.Time
	icons     taskbarIcons
}

func (publisher *taskbarPublisher) publish(content taskbarContent) {
	menu, used := taskbarMenu(content, publisher.hidden, publisher.icons)
	removed, err := jumplist.Set(menu)

	if err != nil {
		log.Printf("taskbar: %v", err)
		return
	}

	if len(removed) > 0 {
		hideItems(publisher.hidden, publisher.published, removed)
		menu, used = taskbarMenu(content, publisher.hidden, publisher.icons)

		if _, err := jumplist.Set(menu); err != nil {
			log.Printf("taskbar: %v", err)
		}
	}

	publisher.published = used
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

func taskbarMenu(content taskbarContent, hidden map[string]time.Time, files taskbarIcons) (jumplist.Menu, map[string]time.Time) {
	hosts := slices.DeleteFunc(slices.Clone(content.hosts), func(host vault.Host) bool { return host.LastUsed.IsZero() })
	slices.SortStableFunc(hosts, func(first, second vault.Host) int {
		return cmp.Or(second.LastUsed.Compare(first.LastUsed), cmp.Compare(first.Title(), second.Title()))
	})

	used := map[string]time.Time{}

	recent := func(flag string, limit int, iconFor func(host vault.Host) string) []jumplist.Item {
		var items []jumplist.Item

		for _, host := range hosts {
			args := flag + " " + host.ID

			if removedAt, ok := hidden[args]; ok && !host.LastUsed.After(removedAt) {
				continue
			}

			title := host.Title()

			if content.settings.HideAddresses {
				title = privacy.RedactIPs(title)
			}

			items = append(items, jumplist.Item{Title: title, Args: args, Icon: iconFor(host)})
			used[args] = host.LastUsed

			if len(items) == limit {
				break
			}
		}

		return items
	}

	hostIcon := func(host vault.Host) string {
		icon, tint := base.HostIcon(content.settings, host.OS)

		if icon == icons.Terminal {
			return files.glyph("host", icons.Server)
		}

		return files.brand(host.OS, icon, tint)
	}

	folderIcon := func(vault.Host) string { return files.glyph("folder", icons.Folder) }

	menu := jumplist.Menu{
		Categories: []jumplist.Category{
			{Title: "Recent hosts", Items: recent(launch.FlagHost, taskbarHosts, hostIcon)},
			{Title: "Files over SFTP", Items: recent(launch.FlagSFTP, taskbarSFTP, folderIcon)},
		},
		Tasks: []jumplist.Item{
			{Title: "New terminal", Args: launch.FlagTerminal, Icon: files.glyph("terminal", icons.Terminal)},
			{Title: "New host", Args: launch.FlagNewHost, Icon: files.glyph("add", icons.Add)},
			{Title: "Search hosts and commands", Args: launch.FlagSearch, Icon: files.glyph("search", icons.Search)},
		},
	}

	if content.canLock {
		menu.Tasks = append(menu.Tasks, jumplist.Item{Title: "Lock Windgate", Args: launch.FlagLock, Icon: files.glyph("lock", icons.Lock)})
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
