package transfer

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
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
	file, err := client.Create("/a.bin")

	if err != nil {
		t.Fatal(err)
	}

	file.Write(old)
	file.Close()
	local := filepath.Join(t.TempDir(), "a.bin")

	if err := os.WriteFile(local, edited, 0o600); err != nil {
		t.Fatal(err)
	}

	job := &Job{Kind: Upload, Local: local, Remote: "/a.bin", Resume: true, Replace: true, client: client, ctx: context.Background()}

	if err := job.upload(); err != nil {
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

type meteredReader struct {
	io.Reader
	left   int
	onZero func()
}

func (reader *meteredReader) Read(data []byte) (int, error) {
	count, err := reader.Reader.Read(data)

	if reader.left > 0 {
		reader.left -= count

		if reader.left <= 0 {
			reader.onZero()
		}
	}

	return count, err
}

func diskServer(t *testing.T, after int, onReceived func()) (*sftp.Client, string) {
	t.Helper()
	clientIn, serverOut := io.Pipe()
	serverIn, clientOut := io.Pipe()

	server, err := sftp.NewServer(struct {
		io.Reader
		io.WriteCloser
	}{&meteredReader{Reader: serverIn, left: after, onZero: onReceived}, serverOut})

	if err != nil {
		t.Fatal(err)
	}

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

	return client, t.TempDir()
}

func write(t *testing.T, name string, data []byte, mode os.FileMode) string {
	t.Helper()

	if err := os.WriteFile(name, data, mode); err != nil {
		t.Fatal(err)
	}

	return name
}

func holds(t *testing.T, name string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(name)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, want) {
		t.Errorf("%s: got %d bytes that don't match the %d wanted", filepath.Base(name), len(got), len(want))
	}
}

func onlyFiles(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)

	if err != nil {
		t.Fatal(err)
	}

	var got []string

	for _, entry := range entries {
		got = append(got, entry.Name())
	}

	if !slices.Equal(got, want) {
		t.Errorf("got files %v, want %v", got, want)
	}
}

func replacing(ctx context.Context, client *sftp.Client, local, remote string) *Job {
	return &Job{Kind: Upload, Local: local, Remote: filepath.ToSlash(remote), Replace: true, client: client, ctx: ctx}
}

func TestReplacingKeepsTheModeAndLeavesNothingBehind(t *testing.T) {
	client, dir := diskServer(t, 0, nil)
	remote := write(t, filepath.Join(dir, "run.sh"), []byte("old"), 0o750)
	local := write(t, filepath.Join(t.TempDir(), "run.sh"), []byte("the new one"), 0o600)
	before, _ := os.Stat(remote)
	job := replacing(context.Background(), client, local, remote)

	if err := job.upload(); err != nil {
		t.Fatal(err)
	}

	holds(t, remote, []byte("the new one"))
	onlyFiles(t, dir, "run.sh")

	if after, _ := os.Stat(remote); after.Mode() != before.Mode() {
		t.Errorf("got mode %v, want %v", after.Mode(), before.Mode())
	}

	if done, total := job.Progress(); done != total || job.Files() != 1 {
		t.Errorf("got %d of %d bytes in %d files", done, total, job.Files())
	}
}

func TestCancellingAReplacementKeepsTheOriginal(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	client, dir := diskServer(t, 1<<20, cancel)
	remote := write(t, filepath.Join(dir, "a.bin"), []byte("the original"), 0o600)
	local := write(t, filepath.Join(t.TempDir(), "a.bin"), make([]byte, 16<<20), 0o600)
	job := replacing(ctx, client, local, remote)

	if err := job.upload(); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want it cancelled", err)
	}

	if done, _ := job.Progress(); done == 0 {
		t.Fatal("it was cancelled before sending anything")
	}

	holds(t, remote, []byte("the original"))
	onlyFiles(t, dir, "a.bin")
}

func TestReplacingALinkChangesTheFileItPointsTo(t *testing.T) {
	client, dir := diskServer(t, 0, nil)
	target := write(t, filepath.Join(dir, "target.txt"), []byte("old"), 0o600)
	link := filepath.Join(dir, "link.txt")

	if err := os.Symlink("target.txt", link); err != nil {
		t.Skip("links need a permission here:", err)
	}

	local := write(t, filepath.Join(t.TempDir(), "link.txt"), []byte("new"), 0o600)

	if err := replacing(context.Background(), client, local, link).upload(); err != nil {
		t.Fatal(err)
	}

	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("got %v, %v, want the link kept", info, err)
	}

	holds(t, target, []byte("new"))
	onlyFiles(t, dir, "link.txt", "target.txt")
}

func TestReplacingWithoutAtomicRenameWritesInPlace(t *testing.T) {
	if err := sftp.SetSFTPExtensions(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		sftp.SetSFTPExtensions("hardlink@openssh.com", posixRename, "statvfs@openssh.com")
	})

	client, dir := diskServer(t, 0, nil)
	remote := write(t, filepath.Join(dir, "a.txt"), []byte("a longer original"), 0o600)
	local := write(t, filepath.Join(t.TempDir(), "a.txt"), []byte("new"), 0o600)

	if err := replacing(context.Background(), client, local, remote).upload(); err != nil {
		t.Fatal(err)
	}

	holds(t, remote, []byte("new"))
	onlyFiles(t, dir, "a.txt")
}

func TestCancelledUploadRemovesTheFileItCreated(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	client, dir := diskServer(t, 1<<20, cancel)
	local := write(t, filepath.Join(t.TempDir(), "new.bin"), make([]byte, 16<<20), 0o600)
	job := &Job{Kind: Upload, Local: local, Remote: filepath.ToSlash(filepath.Join(dir, "new.bin")), client: client, ctx: ctx}

	if err := job.upload(); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want it cancelled", err)
	}

	onlyFiles(t, dir)
}
