package transfer

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"
)

func memoryServer(t *testing.T) *sftp.Client {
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

	return client
}

func TestRetryingAReplacementSendsTheWholeFile(t *testing.T) {
	client := memoryServer(t)
	old := bytes.Repeat([]byte("a"), 2*verifySize)
	edited := append([]byte("changed"), old[7:]...)
	f, err := client.Create("/a.bin")

	if err != nil {
		t.Fatal(err)
	}

	f.Write(old)
	f.Close()
	local := filepath.Join(t.TempDir(), "a.bin")

	if err := os.WriteFile(local, edited, 0o600); err != nil {
		t.Fatal(err)
	}

	j := &Job{Kind: Upload, Local: local, Remote: "/a.bin", Resume: true, Replace: true, client: client, ctx: context.Background()}

	if err := j.upload(); err != nil {
		t.Fatal(err)
	}

	got, err := client.Open("/a.bin")

	if err != nil {
		t.Fatal(err)
	}

	defer got.Close()

	if raw, _ := io.ReadAll(got); !bytes.Equal(raw, edited) {
		t.Fatal("the server kept the old start of the file")
	}
}

func TestCancelledUploadOnlyRemovesWhatItCreated(t *testing.T) {
	client := memoryServer(t)
	existing, err := client.Create("/existing.bin")

	if err != nil {
		t.Fatal(err)
	}

	existing.Close()
	local := filepath.Join(t.TempDir(), "a.bin")

	if err := os.WriteFile(local, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for remote, kept := range map[string]bool{"/new.bin": false, "/existing.bin": true} {
		j := &Job{Kind: Upload, Local: local, Remote: remote, client: client, ctx: ctx}

		if err := j.upload(); err == nil {
			t.Fatalf("%s: got no error from a cancelled upload", remote)
		}

		if _, err := client.Lstat(remote); (err == nil) != kept {
			t.Errorf("%s: got %v, want it kept: %v", remote, err, kept)
		}
	}
}
