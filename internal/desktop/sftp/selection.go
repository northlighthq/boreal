package sftp

import (
	"slices"

	"gioui.org/io/key"

	"github.com/northlighthq/windgate/internal/core/sshx"
)

type selection struct {
	lead   string
	anchor string
	marked map[string]struct{}
}

func (selection *selection) has(name string) bool {
	_, ok := selection.marked[name]
	return ok
}

func (selection *selection) only(name string) {
	selection.lead, selection.anchor = name, name
	selection.marked = map[string]struct{}{name: {}}
}

func (selection *selection) toggle(name string) {
	if selection.marked == nil {
		selection.marked = map[string]struct{}{}
	}

	selection.lead, selection.anchor = name, name

	if selection.has(name) {
		delete(selection.marked, name)
		return
	}

	selection.marked[name] = struct{}{}
}

func (selection *selection) extend(entries []sshx.Entry, name string) {
	from := indexOf(entries, selection.anchor)
	to := indexOf(entries, name)

	if from < 0 || to < 0 {
		selection.only(name)
		return
	}

	selection.lead = name
	selection.marked = map[string]struct{}{}

	for _, entry := range entries[min(from, to) : max(from, to)+1] {
		selection.marked[entry.Name] = struct{}{}
	}
}

func (selection *selection) all(entries []sshx.Entry) {
	selection.marked = map[string]struct{}{}

	for _, entry := range entries {
		selection.marked[entry.Name] = struct{}{}
	}
}

func (selection *selection) click(entries []sshx.Entry, name string, mods key.Modifiers) {
	switch {
	case mods.Contain(key.ModShift):
		selection.extend(entries, name)
	case mods.Contain(key.ModShortcut):
		selection.toggle(name)
	default:
		selection.only(name)
	}
}

func (selection *selection) of(entries []sshx.Entry) []sshx.Entry {
	var out []sshx.Entry

	for _, entry := range entries {
		if selection.has(entry.Name) {
			out = append(out, entry)
		}
	}

	return out
}

func indexOf(entries []sshx.Entry, name string) int {
	return slices.IndexFunc(entries, func(entry sshx.Entry) bool { return entry.Name == name })
}
