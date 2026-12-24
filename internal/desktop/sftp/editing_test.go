package sftp

import (
	"os"
	"testing"

	"github.com/northlighthq/windgate/internal/core/edits"
)

func editedDraft(t *testing.T, panel *Panel, conn *sftpConn, text string) (edits.Draft, edits.Stamp) {
	t.Helper()
	draft, err := panel.drafts.New("host", "/a.conf", "a.conf")

	if err != nil {
		t.Fatal(err)
	}

	info, err := conn.client.Stat("/a.conf")

	if err != nil {
		t.Fatal(err)
	}

	draft.Base = edits.StampOf(info)

	if err := os.WriteFile(panel.drafts.Path(draft), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	mine, err := os.Stat(panel.drafts.Path(draft))

	if err != nil {
		t.Fatal(err)
	}

	return draft, edits.StampOf(mine)
}

func TestSavingAnEditAsksOnlyIfTheServerChanged(t *testing.T) {
	cases := []struct {
		name   string
		theirs string
		answer int
		want   string
		asked  int
		saved  bool
	}{
		{"untouched", "", 0, "my edit", 0, true},
		{"decide later", "someone else", editLater, "someone else", 1, false},
		{"save as a copy", "someone else", editCopy, "someone else", 1, true},
		{"overwrite", "someone else", editOverwrite, "my edit", 1, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			panel, host, conn := remote(t)
			host.answer = tc.answer
			put(t, conn, "/a.conf", "original")
			draft, now := editedDraft(t, panel, conn, "my edit")

			if tc.theirs != "" {
				put(t, conn, "/a.conf", tc.theirs)
			}

			_, saved := panel.push(host, conn, draft, now)

			if saved != tc.saved || len(host.asked) != tc.asked {
				t.Fatalf("got saved %v after %d questions, want %v after %d", saved, len(host.asked), tc.saved, tc.asked)
			}

			wantRemote(t, conn, "/a.conf", tc.want)

			if tc.answer == editCopy {
				wantRemote(t, conn, "/a (2).conf", "my edit")
			}
		})
	}
}

func TestFinishingAnInterruptedEditDoesNotAsk(t *testing.T) {
	panel, host, conn := remote(t)
	put(t, conn, "/a.conf", "original")
	draft, now := editedDraft(t, panel, conn, "my longer edit")
	draft.Sending = true
	put(t, conn, "/a.conf", "my lon")

	if _, saved := panel.push(host, conn, draft, now); !saved || len(host.asked) != 0 {
		t.Fatalf("got saved %v after %d questions, want the upload to finish", saved, len(host.asked))
	}

	wantRemote(t, conn, "/a.conf", "my longer edit")
}
