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

func (s *selection) has(name string) bool {
	_, ok := s.marked[name]
	return ok
}

func (s *selection) only(name string) {
	s.lead, s.anchor = name, name
	s.marked = map[string]struct{}{name: {}}
}

func (s *selection) toggle(name string) {
	if s.marked == nil {
		s.marked = map[string]struct{}{}
	}

	s.lead, s.anchor = name, name

	if s.has(name) {
		delete(s.marked, name)
		return
	}

	s.marked[name] = struct{}{}
}

func (s *selection) extend(entries []sshx.Entry, name string) {
	from := indexOf(entries, s.anchor)
	to := indexOf(entries, name)

	if from < 0 || to < 0 {
		s.only(name)
		return
	}

	s.lead = name
	s.marked = map[string]struct{}{}

	for _, e := range entries[min(from, to) : max(from, to)+1] {
		s.marked[e.Name] = struct{}{}
	}
}

func (s *selection) all(entries []sshx.Entry) {
	s.marked = map[string]struct{}{}

	for _, e := range entries {
		s.marked[e.Name] = struct{}{}
	}
}

func (s *selection) click(entries []sshx.Entry, name string, mods key.Modifiers) {
	switch {
	case mods.Contain(key.ModShift):
		s.extend(entries, name)
	case mods.Contain(key.ModShortcut):
		s.toggle(name)
	default:
		s.only(name)
	}
}

func (s *selection) of(entries []sshx.Entry) []sshx.Entry {
	var out []sshx.Entry

	for _, e := range entries {
		if s.has(e.Name) {
			out = append(out, e)
		}
	}

	return out
}

func indexOf(entries []sshx.Entry, name string) int {
	return slices.IndexFunc(entries, func(e sshx.Entry) bool { return e.Name == name })
}
