package mcp

import (
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"

	"github.com/northlighthq/windgate/internal/core/remotefs"
	"github.com/northlighthq/windgate/internal/core/vault"
)

var withFiles = vault.MCPPolicy{Enabled: true, Read: true, Files: true, Folders: []string{"Production"}}
var withWrite = vault.MCPPolicy{Enabled: true, Read: true, Files: true, WriteFiles: true, Folders: []string{"Production"}}

func withHome(t *testing.T, fixture *fixture) string {
	t.Helper()
	home := t.TempDir()
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()

	srv, err := sftp.NewServer(struct {
		io.Reader
		io.WriteCloser
	}{sr, sw}, sftp.WithServerWorkingDirectory(home))

	if err != nil {
		t.Fatal(err)
	}

	go srv.Serve()

	client, err := sftp.NewClientPipe(cr, cw)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		srv.Close()
		cr.Close()
		client.Close()
	})

	fixture.view.fs = remotefs.New(client)
	return home
}

func TestFilesNeedTheirOwnSwitches(t *testing.T) {
	fixture := setup(t, vault.MCPPolicy{Enabled: true, Read: true, Access: true, Execute: true, AllHosts: true})
	withHome(t, fixture)

	calls := map[string]map[string]any{
		toolListFiles: {"host": "web"},
		toolReadFile:  {"host": "web", "path": "a.txt"},
		toolWriteFile: {"host": "web", "path": "a.txt", "content": "x"},
	}

	for tool, args := range calls {
		if text, isErr := fixture.call(t, tool, args); !isErr || !strings.Contains(text, "working with files") {
			t.Fatalf("%s without Files: %v %q", tool, isErr, text)
		}
	}

	fixture.view.policy = withFiles

	if text, isErr := fixture.call(t, toolWriteFile, map[string]any{"host": "web", "path": "a.txt", "content": "x"}); !isErr || !strings.Contains(text, "writing files") {
		t.Fatalf("write without WriteFiles: %v %q", isErr, text)
	}

	fixture.view.policy = vault.MCPPolicy{Enabled: true, Read: true, WriteFiles: true, AllHosts: true}

	if _, isErr := fixture.call(t, toolWriteFile, map[string]any{"host": "web", "path": "a.txt", "content": "x"}); !isErr {
		t.Fatal("WriteFiles alone allowed a write")
	}

	if len(fixture.view.browse) != 0 {
		t.Fatalf("a host was reached without permission: %v", fixture.view.browse)
	}
}

func TestFilesOnlyReachSharedHosts(t *testing.T) {
	fixture := setup(t, withWrite)
	withHome(t, fixture)

	if text, isErr := fixture.call(t, toolListFiles, map[string]any{"host": "db-01"}); !isErr || !strings.Contains(text, "no host") {
		t.Fatalf("unshared host: %v %q", isErr, text)
	}

	if len(fixture.view.browse) != 0 {
		t.Fatal("an unshared host was reached")
	}
}

func TestListReadAndWriteFiles(t *testing.T) {
	fixture := setup(t, withWrite)
	home := withHome(t, fixture)
	os.WriteFile(filepath.Join(home, "notes.txt"), []byte("hola\n"), 0o644)
	os.WriteFile(filepath.Join(home, "blob.bin"), []byte{0xff, 0xfe, 0x00, 0x01}, 0o644)

	text, isErr := fixture.call(t, toolListFiles, map[string]any{"host": "web"})

	if isErr || !strings.Contains(text, `"name":"notes.txt"`) || !strings.Contains(text, `"type":"file"`) {
		t.Fatalf("list = %v %q", isErr, text)
	}

	if text, isErr := fixture.call(t, toolReadFile, map[string]any{"host": "web", "path": "notes.txt"}); isErr || !strings.Contains(text, `"content":"hola\n"`) || !strings.Contains(text, `"encoding":"utf-8"`) {
		t.Fatalf("read text = %v %q", isErr, text)
	}

	want := base64.StdEncoding.EncodeToString([]byte{0xff, 0xfe, 0x00, 0x01})

	if text, isErr := fixture.call(t, toolReadFile, map[string]any{"host": "web", "path": "blob.bin"}); isErr || !strings.Contains(text, `"encoding":"base64"`) || !strings.Contains(text, want) {
		t.Fatalf("read binary = %v %q", isErr, text)
	}

	if text, isErr := fixture.call(t, toolWriteFile, map[string]any{"host": "web", "path": "notes.txt", "content": "adios\n"}); !isErr || !strings.Contains(text, "overwrite") {
		t.Fatalf("overwrite without asking = %v %q", isErr, text)
	}

	if text, isErr := fixture.call(t, toolWriteFile, map[string]any{"host": "web", "path": "notes.txt", "content": "YWRpb3MK", "encoding": "base64", "overwrite": true}); isErr || !strings.Contains(text, `"bytes":6`) {
		t.Fatalf("overwrite = %v %q", isErr, text)
	}

	if data, _ := os.ReadFile(filepath.Join(home, "notes.txt")); string(data) != "adios\n" {
		t.Fatalf("file = %q", data)
	}

	if _, isErr := fixture.call(t, toolWriteFile, map[string]any{"host": "web", "path": "x", "content": "!!", "encoding": "base64"}); !isErr {
		t.Fatal("bad base64 was accepted")
	}
}

func TestWriteFileNeverTouchesSSH(t *testing.T) {
	fixture := setup(t, withWrite)
	home := withHome(t, fixture)
	os.Mkdir(filepath.Join(home, ".ssh"), 0o700)

	text, isErr := fixture.call(t, toolWriteFile, map[string]any{"host": "web", "path": ".ssh/authorized_keys", "content": "ssh-ed25519 AAAA attacker", "overwrite": true})

	if !isErr || !strings.Contains(text, "grant_access") {
		t.Fatalf("write to authorized_keys = %v %q", isErr, text)
	}

	if entries, _ := os.ReadDir(filepath.Join(home, ".ssh")); len(entries) != 0 {
		t.Fatal("something was written in .ssh")
	}
}

func TestReadKeepsTextWhenCutMidCharacter(t *testing.T) {
	fixture := setup(t, withFiles)
	home := withHome(t, fixture)
	os.WriteFile(filepath.Join(home, "es.txt"), []byte("añadir"), 0o644)

	text, isErr := fixture.call(t, toolReadFile, map[string]any{"host": "web", "path": "es.txt", "maxBytes": 2})

	if isErr || !strings.Contains(text, `"content":"a"`) || !strings.Contains(text, `"encoding":"utf-8"`) || !strings.Contains(text, `"truncated":true`) {
		t.Fatalf("cut read = %v %q", isErr, text)
	}
}

func TestFilesAreLoggedWithThePath(t *testing.T) {
	fixture := setup(t, withWrite)
	withHome(t, fixture)
	fixture.call(t, toolWriteFile, map[string]any{"host": "web", "path": "app.conf", "content": "x"})

	last := fixture.log.records[len(fixture.log.records)-1]

	if last.Tool != toolWriteFile || last.Host != "web" || last.Path != "app.conf" || last.Outcome != OutcomeOK {
		t.Fatalf("record = %+v", last)
	}
}
