package sftp

import (
	"slices"
	"testing"
	"time"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/transfer"
)

func sent(t *testing.T, h *fakeHost, c *sftpConn, name string) *transfer.Job {
	t.Helper()
	j := h.queue.Add(c.client.Client, &transfer.Job{Kind: transfer.Upload, HostID: "host", Local: local(t, name, "text"), Remote: "/" + name}, nil)
	settle(t, h)
	return j
}

func TestOnlyNewUploadsFly(t *testing.T) {
	_, h, c := remote(t)
	now := time.Now()
	var f flights

	sent(t, h, c, "before.txt")
	f.sync(now, h.queue.Jobs())

	if got := f.to("host", "/"); len(got) != 0 {
		t.Fatalf("got %v, want nothing for an upload that ended before the panel opened", got)
	}

	sent(t, h, c, "quick.txt")
	f.sync(now.Add(20*time.Millisecond), h.queue.Jobs())

	if got := f.to("host", "/"); len(got) != 1 || got["quick.txt"] == nil {
		t.Fatalf("got %v, want the upload that ended between two frames", got)
	}

	if got := f.to("host", "/other"); len(got) != 0 {
		t.Fatalf("got %v in a folder nothing is going to", got)
	}
}

func TestUploadsNotListedYetAreAdded(t *testing.T) {
	flying := map[string]*flight{
		"a.txt":   {entry: sshx.Entry{Name: "a.txt"}},
		"new.txt": {entry: sshx.Entry{Name: "new.txt"}},
	}
	entries := []sshx.Entry{{Name: "a.txt"}, {Name: "b.txt"}}
	var g ghostList
	got, ghosts := g.with(entries, flying)

	if want := []string{"a.txt", "b.txt", "new.txt"}; !slices.Equal(names(got), want) {
		t.Fatalf("got %v, want %v", names(got), want)
	}

	if _, ok := ghosts["new.txt"]; !ok || len(ghosts) != 1 {
		t.Fatalf("got %v, want only the file the server doesn't list yet", ghosts)
	}

	if len(entries) != 2 {
		t.Fatal("the server's list was changed")
	}
}
