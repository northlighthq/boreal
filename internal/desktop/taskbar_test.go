package desktop

import (
	"testing"
	"time"

	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/launch"
	"github.com/northlighthq/windgate/internal/core/vault"
)

func isolateConfig(t *testing.T) {
	t.Helper()
	t.Setenv("AppData", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
}

func TestTaskbarMenuListsUsedHostsNewestFirst(t *testing.T) {
	isolateConfig(t)
	now := time.Now()
	content := taskbarContent{settings: config.Settings{HideAddresses: true}, hosts: []vault.Host{
		{ID: "old", Label: "Old", LastUsed: now.Add(-time.Hour)},
		{ID: "never", Label: "Never"},
		{ID: "new", Address: "10.0.0.5", LastUsed: now},
	}}

	menu, _ := taskbarMenu(content, nil, taskbarIcons{})
	items := menu.Categories[0].Items

	if len(items) != 2 || items[0].Args != launch.FlagHost+" new" || items[1].Args != launch.FlagHost+" old" {
		t.Fatalf("got %+v, want new then old", items)
	}

	if items[0].Title == "10.0.0.5" {
		t.Fatalf("got the address %q, want it hidden", items[0].Title)
	}
}

func TestRemovedTaskbarItemReturnsOnlyAfterUse(t *testing.T) {
	isolateConfig(t)

	host := vault.Host{ID: "web", Label: "Web", LastUsed: time.Now()}
	args := launch.FlagHost + " " + host.ID
	_, published := taskbarMenu(taskbarContent{hosts: []vault.Host{host}}, nil, taskbarIcons{})

	hideItems(map[string]time.Time{}, published, []string{args})
	hidden := loadHiddenItems()
	menu, _ := taskbarMenu(taskbarContent{hosts: []vault.Host{host}}, hidden, taskbarIcons{})

	if got := len(menu.Categories[0].Items); got != 0 {
		t.Fatalf("got %d items after removal, want 0", got)
	}

	if got := len(menu.Categories[1].Items); got != 1 {
		t.Fatalf("got %d SFTP items, want 1", got)
	}

	host.LastUsed = host.LastUsed.Add(time.Minute)
	menu, _ = taskbarMenu(taskbarContent{hosts: []vault.Host{host}}, hidden, taskbarIcons{})

	if got := len(menu.Categories[0].Items); got != 1 {
		t.Fatalf("got %d items after using the host again, want 1", got)
	}
}
