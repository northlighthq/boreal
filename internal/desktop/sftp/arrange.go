package sftp

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/format"
	"github.com/northlighthq/windgate/internal/core/sshx"
)

type viewOptions struct {
	sort    string
	reverse bool
	hidden  bool
	query   string
}

type arranged struct {
	source  []sshx.Entry
	options viewOptions
	out     []sshx.Entry
}

func options(settings config.Settings, query string) viewOptions {
	return viewOptions{sort: settings.SFTPSort, reverse: settings.SFTPReverse, hidden: !settings.SFTPHideHidden, query: query}
}

func (arranged *arranged) of(entries []sshx.Entry, viewOptions viewOptions) []sshx.Entry {
	same := len(entries) == len(arranged.source) && (len(entries) == 0 || &entries[0] == &arranged.source[0])

	if same && viewOptions == arranged.options {
		return arranged.out
	}

	arranged.source, arranged.options, arranged.out = entries, viewOptions, arrange(entries, viewOptions)
	return arranged.out
}

func arrange(entries []sshx.Entry, viewOptions viewOptions) []sshx.Entry {
	query := strings.ToLower(viewOptions.query)
	out := make([]sshx.Entry, 0, len(entries))

	for _, entry := range entries {
		if !viewOptions.hidden && strings.HasPrefix(entry.Name, ".") {
			continue
		}

		if strings.Contains(strings.ToLower(entry.Name), query) {
			out = append(out, entry)
		}
	}

	slices.SortStableFunc(out, func(first, second sshx.Entry) int {
		if first.Folder() != second.Folder() {
			if first.Folder() {
				return -1
			}

			return 1
		}

		order := compare(first, second, viewOptions.sort)

		if viewOptions.reverse {
			return -order
		}

		return order
	})
	return out
}

func compare(first, second sshx.Entry, by string) int {
	byName := cmp.Compare(strings.ToLower(first.Name), strings.ToLower(second.Name))

	switch by {
	case config.SFTPSortSize:
		return cmp.Or(cmp.Compare(first.Size, second.Size), byName)
	case config.SFTPSortModified:
		return cmp.Or(first.ModTime.Compare(second.ModTime), byName)
	}

	return byName
}

func summary(picked []sshx.Entry, visible, all int, loading bool) string {
	if loading {
		return "Loading…"
	}

	if len(picked) > 0 {
		var size int64

		for _, entry := range picked {
			if !entry.Folder() {
				size += entry.Size
			}
		}

		if size == 0 {
			return fmt.Sprintf("%d selected", len(picked))
		}

		return fmt.Sprintf("%d selected · %s", len(picked), format.Size(size))
	}

	if visible != all {
		return fmt.Sprintf("%d of %d items", visible, all)
	}

	return fmt.Sprintf("%d items", all)
}

func paths(cwd string, picked []sshx.Entry) string {
	out := make([]string, len(picked))

	for index, entry := range picked {
		out[index] = path.Join(cwd, entry.Name)
	}

	return strings.Join(out, "\n")
}

func firstSet(values ...string) string {
	return cmp.Or(values...)
}

func resolvePath(input, cwd, home string) string {
	switch {
	case input == "":
		return cwd
	case input == "~":
		return home
	case strings.HasPrefix(input, "~/"):
		return path.Join(home, input[2:])
	case path.IsAbs(input), len(input) > 1 && input[1] == ':':
		return path.Clean(input)
	}

	return path.Join(cwd, input)
}
