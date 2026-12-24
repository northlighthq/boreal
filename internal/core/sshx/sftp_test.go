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

	f, err := client.Create(keptFile)

	if err != nil {
		t.Fatal(err)
	}

	f.Close()

	if err := client.Symlink("/releases", "/site/current"); err != nil {
		t.Fatal(err)
	}

	return &SFTP{Client: client}
}

func TestRemovingALinkKeepsItsTarget(t *testing.T) {
	for _, name := range []string{"/site/current", "/site"} {
		t.Run(name, func(t *testing.T) {
			s := linkedSFTP(t)

			if err := s.RemoveAll(name); err != nil {
				t.Fatal(err)
			}

			if _, err := s.Lstat(name); !os.IsNotExist(err) {
				t.Fatalf("%s is still there: %v", name, err)
			}

			if _, err := s.Stat(keptFile); err != nil {
				t.Fatal("deleting a link deleted what it points to")
			}
		})
	}
}
