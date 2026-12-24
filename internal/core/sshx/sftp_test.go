package sshx

import (
	"io"
	"os"
	"testing"

	"github.com/pkg/sftp"
)

const keptFile = "/releases/keep.txt"

func linkedSFTP(t *testing.T) *SFTP {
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

	for _, dir := range []string{"/releases", "/site"} {
		if err := client.Mkdir(dir); err != nil {
			t.Fatal(err)
		}
	}

	file, err := client.Create(keptFile)

	if err != nil {
		t.Fatal(err)
	}

	file.Close()

	if err := client.Symlink("/releases", "/site/current"); err != nil {
		t.Fatal(err)
	}

	return &SFTP{Client: client}
}

func TestRemovingALinkKeepsItsTarget(t *testing.T) {
	for _, name := range []string{"/site/current", "/site"} {
		t.Run(name, func(t *testing.T) {
			files := linkedSFTP(t)

			if err := files.RemoveAll(name); err != nil {
				t.Fatal(err)
			}

			if _, err := files.Lstat(name); !os.IsNotExist(err) {
				t.Fatalf("%s is still there: %v", name, err)
			}

			if _, err := files.Stat(keptFile); err != nil {
				t.Fatal("deleting a link deleted what it points to")
			}
		})
	}
}

func TestListMarksLinksToFolders(t *testing.T) {
	entries, err := linkedSFTP(t).List("/site")

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 || entries[0].IsDir || !entries[0].Folder() || entries[0].Target != "/releases" {
		t.Fatalf("got %+v, want one link to a folder", entries)
	}
}
