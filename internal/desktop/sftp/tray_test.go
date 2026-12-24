package sftp

import (
	"testing"

	"github.com/northlighthq/windgate/internal/core/transfer"
)

func TestHeadlineSaysWhatMatters(t *testing.T) {
	cases := []struct {
		counts tally
		want   string
	}{
		{tally{active: 1, uploading: 1, name: "a.txt", failed: 1}, "Uploading a.txt"},
		{tally{active: 1, name: "a.txt"}, "Downloading a.txt"},
		{tally{active: 3, uploading: 3, name: "a.txt"}, "Uploading 3 files"},
		{tally{active: 3, uploading: 1, name: "a.txt"}, "Transferring 3 files"},
		{tally{finished: 4, failed: 1}, "1 failed · 4 done"},
		{tally{finished: 4, waiting: 2}, "2 files waiting to finish"},
		{tally{finished: 1, uploaded: 1}, "1 file uploaded"},
		{tally{finished: 2}, "2 files downloaded"},
		{tally{cancelled: 2}, "2 files cancelled"},
		{tally{finished: 1, uploaded: 1, cancelled: 2}, "1 file uploaded"},
	}

	for _, tc := range cases {
		if got := tc.counts.headline(); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestRetriedTransferStopsCountingAsFailed(t *testing.T) {
	panel, host, conn := remote(t)
	source := local(t, "a.txt", "text")
	send := func() {
		t.Helper()
		host.queue.Add(conn.client.Client, &transfer.Job{Kind: transfer.Upload, Local: source, Remote: "/new/a.txt"}, nil)
		settle(t, host)
	}

	send()

	if got := panel.tray.count(host.queue.Jobs(), 0); got.failed != 1 {
		t.Fatalf("got %+v, want one failure", got)
	}

	if err := conn.client.Mkdir("/new"); err != nil {
		t.Fatal(err)
	}

	send()

	if got := panel.tray.count(host.queue.Jobs(), 0); got.failed != 0 || got.finished != 1 {
		t.Fatalf("got %+v, want only the finished one", got)
	}
}
