package edits

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func opened(t *testing.T, root string) *Store {
	t.Helper()
	s := Open(root)
	t.Cleanup(s.Close)
	return s
}

func draft(t *testing.T, s *Store, name string) Draft {
	t.Helper()
	d, err := s.New("host", "/srv/"+name, name)

	if err != nil {
		t.Fatal(err)
	}

	write(t, s.Path(d), "original")
	info, err := os.Stat(s.Path(d))

	if err != nil {
		t.Fatal(err)
	}

	d.Synced = StampOf(info)

	if err := s.Save(d); err != nil {
		t.Fatal(err)
	}

	return d
}

func write(t *testing.T, path, text string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestUnsavedChangesSurviveClosing(t *testing.T) {
	root := t.TempDir()
	first := opened(t, root)
	clean := draft(t, first, "clean.conf")
	edited := draft(t, first, "edited.conf")
	write(t, first.Path(edited), "edited by hand")
	first.Close()

	if _, err := os.Stat(first.Path(clean)); !os.IsNotExist(err) {
		t.Errorf("a copy without changes was left behind: %v", err)
	}

	next := opened(t, root)
	got := next.Adopt()

	if len(got) != 1 || got[0].ID != edited.ID || got[0].Remote != "/srv/edited.conf" {
		t.Fatalf("got %+v, want only the edited draft", got)
	}

	if raw, _ := os.ReadFile(next.Path(got[0])); string(raw) != "edited by hand" {
		t.Fatalf("got %q, want the edited text", raw)
	}
}

func TestInterruptedUploadCountsAsUnsaved(t *testing.T) {
	s := opened(t, t.TempDir())
	d := draft(t, s, "a.conf")

	if got := s.Unsaved(); len(got) != 0 {
		t.Fatalf("got %+v, want nothing before editing", got)
	}

	d.Sending = true
	s.Save(d)

	if got := s.Unsaved(); len(got) != 1 {
		t.Fatalf("got %+v, want the draft whose upload didn't finish", got)
	}
}

func TestAdoptLeavesDraftsOfAnotherWindow(t *testing.T) {
	root := t.TempDir()
	owner := opened(t, root)
	d := draft(t, owner, "a.conf")
	write(t, owner.Path(d), "still typing here")

	other := opened(t, root)

	if got := other.Adopt(); len(got) != 0 {
		t.Fatalf("got %+v, want none while its window is open", got)
	}

	old := time.Now().Add(-2 * abandoned)

	if err := os.Chtimes(filepath.Join(root, d.ID, aliveFile), old, old); err != nil {
		t.Fatal(err)
	}

	if got := other.Adopt(); len(got) != 1 {
		t.Fatalf("got %+v, want the draft of a window that crashed", got)
	}
}
