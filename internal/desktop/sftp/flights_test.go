package sftp

import (
	"slices"
	"testing"
	"time"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/transfer"
)

func sent(t *testing.T, host *fakeHost, conn *sftpConn, name string) *transfer.Job {
	t.Helper()
	job := host.queue.Add(conn.client.Client, &transfer.Job{Kind: transfer.Upload, HostID: "host", Local: local(t, name, "text"), Remote: "/" + name}, nil)
	settle(t, host)
	return job
}

func TestOnlyNewUploadsFly(t *testing.T) {
	_, host, conn := remote(t)
	now := time.Now()
	var moving flights

	sent(t, host, conn, "before.txt")
	moving.sync(now, host.queue.Jobs())

	if got := moving.to("host", "/"); len(got) != 0 {
		t.Fatalf("got %v, want nothing for an upload that ended before the panel opened", got)
	}

	sent(t, host, conn, "quick.txt")
	moving.sync(now.Add(20*time.Millisecond), host.queue.Jobs())

	if got := moving.to("host", "/"); len(got) != 1 || got["quick.txt"] == nil {
		t.Fatalf("got %v, want the upload that ended between two frames", got)
	}

	if got := moving.to("host", "/other"); len(got) != 0 {
		t.Fatalf("got %v in a folder nothing is going to", got)
	}
}

func TestUploadsNotListedYetAreAdded(t *testing.T) {
	flying := map[string]*flight{
		"a.txt":   {entry: sshx.Entry{Name: "a.txt"}},
		"new.txt": {entry: sshx.Entry{Name: "new.txt"}},
	}
	entries := []sshx.Entry{{Name: "a.txt"}, {Name: "b.txt"}}
	var group ghostList
	got, ghosts := group.with(entries, flying)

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
