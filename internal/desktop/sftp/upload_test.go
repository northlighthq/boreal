package sftp

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"github.com/northlighthq/windgate/internal/common/toast"
	"github.com/northlighthq/windgate/internal/core/edits"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/transfer"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

type fakeHost struct {
	base.Host
	queue  *transfer.Queue
	toasts toast.Stack
	asked  []base.Choice
	answer int
	all    bool
}

func (h *fakeHost) Transfers() *transfer.Queue { return h.queue }
func (h *fakeHost) Toasts() *toast.Stack       { return &h.toasts }
func (h *fakeHost) Invalidate()                {}

func (h *fakeHost) AskChoice(c base.Choice) (int, bool, bool) {
	h.asked = append(h.asked, c)
	return h.answer, h.all, true
}

func remote(t *testing.T) (*Panel, *fakeHost, *sftpConn) {
	t.Helper()
	clientIn, serverOut := io.Pipe()
	serverIn, clientOut := io.Pipe()

	server := sftp.NewRequestServer(struct {
		io.Reader
		io.WriteCloser
	}{serverIn, serverOut}, sftp.InMemHandler())

	go server.Serve()

	client, err := sftp.NewClientPipe(clientIn, clientOut)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		server.Close()
		clientIn.Close()
		client.Close()
	})

	h := &fakeHost{queue: transfer.New(nil)}
	drafts := edits.Open(t.TempDir())
	t.Cleanup(drafts.Close)
	return &Panel{h: h, drafts: drafts}, h, &sftpConn{hostID: "host", client: &sshx.SFTP{Client: client}}
}

func put(t *testing.T, c *sftpConn, name, text string) {
	t.Helper()
	f, err := c.client.Create(name)

	if err != nil {
		t.Fatal(err)
	}

	io.WriteString(f, text)
	f.Close()
}

func wantRemote(t *testing.T, c *sftpConn, name, want string) {
	t.Helper()
	f, err := c.client.Open(name)

	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	defer f.Close()

	if raw, _ := io.ReadAll(f); string(raw) != want {
		t.Errorf("%s: got %q, want %q", name, raw, want)
	}
}

func local(t *testing.T, name, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)

	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	return p
}

func settle(t *testing.T, h *fakeHost) {
	t.Helper()

	for range 200 {
		if h.queue.Active() == 0 {
			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("the transfers didn't finish")
}

func TestUploadAsksBeforeReplacing(t *testing.T) {
	cases := []struct {
		name   string
		answer int
		kept   string
		copied bool
	}{
		{"skip", uploadSkip, "server", false},
		{"keep both", uploadKeepBoth, "server", true},
		{"replace", uploadReplace, "mine", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, h, c := remote(t)
			h.answer = tc.answer
			put(t, c, "/a.txt", "server")
			p.uploadPaths(h, c, []string{local(t, "a.txt", "mine"), local(t, "new.txt", "new")}, "/")
			settle(t, h)

			if len(h.asked) != 1 {
				t.Fatalf("asked %d times, want once for the file that exists", len(h.asked))
			}

			wantRemote(t, c, "/a.txt", tc.kept)
			wantRemote(t, c, "/new.txt", "new")

			if tc.copied {
				wantRemote(t, c, "/a (2).txt", "mine")
			}
		})
	}
}

func TestUploadRemembersTheAnswerForAll(t *testing.T) {
	p, h, c := remote(t)
	h.answer, h.all = uploadReplace, true
	put(t, c, "/a.txt", "server")
	put(t, c, "/b.txt", "server")
	p.uploadPaths(h, c, []string{local(t, "a.txt", "mine"), local(t, "b.txt", "mine")}, "/")
	settle(t, h)

	if len(h.asked) != 1 {
		t.Fatalf("asked %d times, want 1", len(h.asked))
	}

	wantRemote(t, c, "/b.txt", "mine")
}

func TestUploadKeepsTwoFilesWithTheSameName(t *testing.T) {
	p, h, c := remote(t)
	p.uploadPaths(h, c, []string{local(t, "a.txt", "one"), local(t, "a.txt", "two")}, "/")
	settle(t, h)
	wantRemote(t, c, "/a.txt", "one")
	wantRemote(t, c, "/a (2).txt", "two")
}
