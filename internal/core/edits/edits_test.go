package edits

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func opened(t *testing.T, root string) *Store {
	t.Helper()
	store := Open(root)
	t.Cleanup(store.Close)
	return store
}

func draft(t *testing.T, store *Store, name string) Draft {
	t.Helper()
	edited, err := store.New("host", "/srv/"+name, name)

	if err != nil {
		t.Fatal(err)
	}

	write(t, store.Path(edited), "original")
	info, err := os.Stat(store.Path(edited))

	if err != nil {
		t.Fatal(err)
	}

	edited.Synced = StampOf(info)

	if err := store.Save(edited); err != nil {
		t.Fatal(err)
	}

	return edited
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
	store := opened(t, t.TempDir())
	edited := draft(t, store, "a.conf")

	if got := store.Unsaved(); len(got) != 0 {
		t.Fatalf("got %+v, want nothing before editing", got)
	}

	edited.Sending = true
	store.Save(edited)

	if got := store.Unsaved(); len(got) != 1 {
		t.Fatalf("got %+v, want the draft whose upload didn't finish", got)
	}
}

func TestAdoptLeavesDraftsOfAnotherWindow(t *testing.T) {
	root := t.TempDir()
	owner := opened(t, root)
	edited := draft(t, owner, "a.conf")
	write(t, owner.Path(edited), "still typing here")

	other := opened(t, root)

	if got := other.Adopt(); len(got) != 0 {
		t.Fatalf("got %+v, want none while its window is open", got)
	}

	old := time.Now().Add(-2 * abandoned)

	if err := os.Chtimes(filepath.Join(root, edited.ID, aliveFile), old, old); err != nil {
		t.Fatal(err)
	}

	if got := other.Adopt(); len(got) != 1 {
		t.Fatalf("got %+v, want the draft of a window that crashed", got)
	}
}
