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

func (host *fakeHost) Transfers() *transfer.Queue { return host.queue }
func (host *fakeHost) Toasts() *toast.Stack       { return &host.toasts }
func (host *fakeHost) Invalidate()                {}

func (host *fakeHost) AskChoice(choice base.Choice) (int, bool, bool) {
	host.asked = append(host.asked, choice)
	return host.answer, host.all, true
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

	host := &fakeHost{queue: transfer.New(nil)}
	drafts := edits.Open(t.TempDir())
	t.Cleanup(drafts.Close)
	return &Panel{app: host, drafts: drafts}, host, &sftpConn{hostID: "host", client: &sshx.SFTP{Client: client}}
}

func put(t *testing.T, conn *sftpConn, name, text string) {
	t.Helper()
	file, err := conn.client.Create(name)

	if err != nil {
		t.Fatal(err)
	}

	io.WriteString(file, text)
	file.Close()
}

func wantRemote(t *testing.T, conn *sftpConn, name, want string) {
	t.Helper()
	file, err := conn.client.Open(name)

	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	defer file.Close()

	if raw, _ := io.ReadAll(file); string(raw) != want {
		t.Errorf("%s: got %q, want %q", name, raw, want)
	}
}

func local(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func settle(t *testing.T, host *fakeHost) {
	t.Helper()

	for range 200 {
		if host.queue.Active() == 0 {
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
			panel, host, conn := remote(t)
			host.answer = tc.answer
			put(t, conn, "/a.txt", "server")
			panel.uploadPaths(host, conn, []string{local(t, "a.txt", "mine"), local(t, "new.txt", "new")}, "/")
			settle(t, host)

			if len(host.asked) != 1 {
				t.Fatalf("asked %d times, want once for the file that exists", len(host.asked))
			}

			wantRemote(t, conn, "/a.txt", tc.kept)
			wantRemote(t, conn, "/new.txt", "new")

			if tc.copied {
				wantRemote(t, conn, "/a (2).txt", "mine")
			}
		})
	}
}

func TestUploadRemembersTheAnswerForAll(t *testing.T) {
	panel, host, conn := remote(t)
	host.answer, host.all = uploadReplace, true
	put(t, conn, "/a.txt", "server")
	put(t, conn, "/b.txt", "server")
	panel.uploadPaths(host, conn, []string{local(t, "a.txt", "mine"), local(t, "b.txt", "mine")}, "/")
	settle(t, host)

	if len(host.asked) != 1 {
		t.Fatalf("asked %d times, want 1", len(host.asked))
	}

	wantRemote(t, conn, "/b.txt", "mine")
}

func TestUploadKeepsTwoFilesWithTheSameName(t *testing.T) {
	panel, host, conn := remote(t)
	panel.uploadPaths(host, conn, []string{local(t, "a.txt", "one"), local(t, "a.txt", "two")}, "/")
	settle(t, host)
	wantRemote(t, conn, "/a.txt", "one")
	wantRemote(t, conn, "/a (2).txt", "two")
}
