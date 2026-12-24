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

func options(s config.Settings, query string) viewOptions {
	return viewOptions{sort: s.SFTPSort, reverse: s.SFTPReverse, hidden: !s.SFTPHideHidden, query: query}
}

func (v *arranged) of(entries []sshx.Entry, o viewOptions) []sshx.Entry {
	same := len(entries) == len(v.source) && (len(entries) == 0 || &entries[0] == &v.source[0])

	if same && o == v.options {
		return v.out
	}

	v.source, v.options, v.out = entries, o, arrange(entries, o)
	return v.out
}

func arrange(entries []sshx.Entry, o viewOptions) []sshx.Entry {
	query := strings.ToLower(o.query)
	out := make([]sshx.Entry, 0, len(entries))

	for _, e := range entries {
		if !o.hidden && strings.HasPrefix(e.Name, ".") {
			continue
		}

		if strings.Contains(strings.ToLower(e.Name), query) {
			out = append(out, e)
		}
	}

	slices.SortStableFunc(out, func(a, b sshx.Entry) int {
		if a.Folder() != b.Folder() {
			if a.Folder() {
				return -1
			}

			return 1
		}

		order := compare(a, b, o.sort)

		if o.reverse {
			return -order
		}

		return order
	})
	return out
}

func compare(a, b sshx.Entry, by string) int {
	byName := cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))

	switch by {
	case config.SFTPSortSize:
		return cmp.Or(cmp.Compare(a.Size, b.Size), byName)
	case config.SFTPSortModified:
		return cmp.Or(a.ModTime.Compare(b.ModTime), byName)
	}

	return byName
}

func summary(picked []sshx.Entry, visible, all int, loading bool) string {
	if loading {
		return "Loading…"
	}

	if len(picked) > 1 {
		var size int64

		for _, e := range picked {
			if !e.Folder() {
				size += e.Size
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

	for i, e := range picked {
		out[i] = path.Join(cwd, e.Name)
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
