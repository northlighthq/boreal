package sftp

import (
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/sshx"
)

func names(entries []sshx.Entry) []string {
	out := make([]string, len(entries))

	for index, entry := range entries {
		out[index] = entry.Name
	}

	return out
}

func sample() []sshx.Entry {
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return []sshx.Entry{
		{Name: "b.txt", Size: 10, ModTime: day.AddDate(0, 0, 3)},
		{Name: "src", IsDir: true, ModTime: day},
		{Name: ".env", Size: 30, ModTime: day.AddDate(0, 0, 2)},
		{Name: "current", LinkDir: true, ModTime: day.AddDate(0, 0, 9)},
		{Name: "A.txt", Size: 20, ModTime: day.AddDate(0, 0, 1)},
	}
}

func TestArrange(t *testing.T) {
	cases := []struct {
		name string
		o    viewOptions
		want []string
	}{
		{"by name, folders and linked folders first", viewOptions{hidden: true}, []string{"current", "src", ".env", "A.txt", "b.txt"}},
		{"reversed keeps folders first", viewOptions{hidden: true, reverse: true}, []string{"src", "current", "b.txt", "A.txt", ".env"}},
		{"by size", viewOptions{hidden: true, sort: config.SFTPSortSize}, []string{"current", "src", "b.txt", "A.txt", ".env"}},
		{"by date", viewOptions{hidden: true, sort: config.SFTPSortModified}, []string{"src", "current", "A.txt", ".env", "b.txt"}},
		{"without hidden files", viewOptions{}, []string{"current", "src", "A.txt", "b.txt"}},
		{"filtered ignoring case", viewOptions{hidden: true, query: "a.T"}, []string{"A.txt"}},
	}

	for _, tc := range cases {
		if got := names(arrange(sample(), tc.o)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestResolvePath(t *testing.T) {
	cases := map[string]string{
		"":            "/srv/app",
		"~":           "/home/me",
		"~/logs":      "/home/me/logs",
		"logs":        "/srv/app/logs",
		"..":          "/srv",
		"/etc/nginx/": "/etc/nginx",
		"C:/Users":    "C:/Users",
	}

	for input, want := range cases {
		if got := resolvePath(input, "/srv/app", "/home/me"); got != want {
			t.Errorf("%q: got %q, want %q", input, got, want)
		}
	}
}

func TestSelection(t *testing.T) {
	entries := arrange(sample(), viewOptions{hidden: true})
	var picked selection

	check := func(step string, want ...string) {
		t.Helper()

		if got := names(picked.of(entries)); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", step, got, want)
		}
	}

	picked.click(entries, "src", 0)
	check("click", "src")
	picked.click(entries, "A.txt", key.ModShift)
	check("shift click", "src", ".env", "A.txt")
	picked.click(entries, "current", key.ModShift)
	check("shift click the other way keeps the anchor", "current", "src")
	picked.click(entries, "b.txt", key.ModShortcut)
	check("add one", "current", "src", "b.txt")
	picked.click(entries, "src", key.ModShortcut)
	check("take one out", "current", "b.txt")
}

func TestHiddenEntriesLeaveTheSelection(t *testing.T) {
	var picked selection
	picked.all(sample())
	visible := arrange(sample(), viewOptions{query: "txt"})

	if got := names(picked.of(visible)); !slices.Equal(got, []string{"A.txt", "b.txt"}) {
		t.Fatalf("got %v: an action must only reach what is on screen", got)
	}
}

func TestMeter(t *testing.T) {
	var gauge meter
	now := time.Now()

	if got, _ := gauge.parts(now, 4096, 14336); got != "" {
		t.Fatalf("got %q before there is a speed to show", got)
	}

	if speed, left := gauge.parts(now.Add(time.Second), 6144, 14336); speed != "2.0 KB/s" || left != "4s" {
		t.Fatalf("got %q and %q, want 2.0 KB/s and 4s", speed, left)
	}
}
