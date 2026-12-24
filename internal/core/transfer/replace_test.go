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

func TestRetryingAReplacementSendsTheWholeFile(t *testing.T) {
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

	defer client.Close()
	defer clientIn.Close()
	defer server.Close()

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
