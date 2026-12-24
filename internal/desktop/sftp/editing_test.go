package sftp

import (
	"os"
	"testing"

	"github.com/northlighthq/windgate/internal/core/edits"
)

func editedDraft(t *testing.T, p *Panel, c *sftpConn, text string) (edits.Draft, edits.Stamp) {
	t.Helper()
	d, err := p.drafts.New("host", "/a.conf", "a.conf")

	if err != nil {
		t.Fatal(err)
	}

	info, err := c.client.Stat("/a.conf")

	if err != nil {
		t.Fatal(err)
	}

	d.Base = edits.StampOf(info)

	if err := os.WriteFile(p.drafts.Path(d), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	mine, err := os.Stat(p.drafts.Path(d))

	if err != nil {
		t.Fatal(err)
	}

	return d, edits.StampOf(mine)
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
			p, h, c := remote(t)
			h.answer = tc.answer
			put(t, c, "/a.conf", "original")
			d, now := editedDraft(t, p, c, "my edit")

			if tc.theirs != "" {
				put(t, c, "/a.conf", tc.theirs)
			}

			_, saved := p.push(h, c, d, now)

			if saved != tc.saved || len(h.asked) != tc.asked {
				t.Fatalf("got saved %v after %d questions, want %v after %d", saved, len(h.asked), tc.saved, tc.asked)
			}

			wantRemote(t, c, "/a.conf", tc.want)

			if tc.answer == editCopy {
				wantRemote(t, c, "/a (2).conf", "my edit")
			}
		})
	}
}

func TestFinishingAnInterruptedEditDoesNotAsk(t *testing.T) {
	p, h, c := remote(t)
	put(t, c, "/a.conf", "original")
	d, now := editedDraft(t, p, c, "my longer edit")
	d.Sending = true
	put(t, c, "/a.conf", "my lon")

	if _, saved := p.push(h, c, d, now); !saved || len(h.asked) != 0 {
		t.Fatalf("got saved %v after %d questions, want the upload to finish", saved, len(h.asked))
	}

	wantRemote(t, c, "/a.conf", "my longer edit")
}
