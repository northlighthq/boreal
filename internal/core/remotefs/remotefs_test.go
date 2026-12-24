package remotefs

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pkg/sftp"
)

func pair(t *testing.T) (FS, string) {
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

	return New(client), home
}

func leftovers(t *testing.T, dir string) {
	t.Helper()
	entries, _ := os.ReadDir(dir)

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), tmpPrefix) {
			t.Fatalf("temporary file left behind: %s", entry.Name())
		}
	}
}

func TestListPutsFoldersFirstAndCaps(t *testing.T) {
	files, home := pair(t)
	os.Mkdir(filepath.Join(home, "zeta"), 0o755)
	os.WriteFile(filepath.Join(home, "Alpha.txt"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(home, "beta.txt"), []byte("bb"), 0o644)

	_, entries, truncated, err := files.List("", 0)

	if err != nil || truncated {
		t.Fatalf("list: %v %v", truncated, err)
	}

	var names []string

	for _, entry := range entries {
		names = append(names, entry.Name+":"+entry.Type)
	}

	if got := strings.Join(names, ","); got != "zeta:folder,Alpha.txt:file,beta.txt:file" {
		t.Fatalf("entries = %s", got)
	}

	if _, entries, truncated, _ := files.List(".", 2); len(entries) != 2 || !truncated {
		t.Fatalf("capped list = %d %v", len(entries), truncated)
	}

	if _, _, _, err := files.List("Alpha.txt", 0); !errors.Is(err, ErrNotDir) {
		t.Fatalf("listing a file: %v", err)
	}
}

func TestReadWindowsAndTruncates(t *testing.T) {
	files, home := pair(t)
	os.WriteFile(filepath.Join(home, "log.txt"), []byte("0123456789"), 0o644)

	got, err := files.Read("log.txt", 2, 4)

	if err != nil || string(got.Data) != "2345" || !got.Truncated || got.Size != 10 {
		t.Fatalf("read = %+v, %v", got, err)
	}

	if got, _ := files.Read("log.txt", 0, 0); string(got.Data) != "0123456789" || got.Truncated {
		t.Fatalf("whole read = %+v", got)
	}

	os.Mkdir(filepath.Join(home, "dir"), 0o755)

	if _, err := files.Read("dir", 0, 0); !errors.Is(err, ErrIsDir) {
		t.Fatalf("reading a folder: %v", err)
	}
}

func TestWriteCreatesAndOnlyOverwritesWhenAsked(t *testing.T) {
	files, home := pair(t)
	path := filepath.Join(home, "app.conf")

	written, err := files.Write("app.conf", []byte("one\n"), false)

	if err != nil || !written.Created || written.Bytes != 4 {
		t.Fatalf("create = %+v, %v", written, err)
	}

	if _, err := files.Write("app.conf", []byte("two\n"), false); !errors.Is(err, ErrExists) {
		t.Fatalf("overwrite without asking: %v", err)
	}

	if data, _ := os.ReadFile(path); string(data) != "one\n" {
		t.Fatalf("file changed without overwrite: %q", data)
	}

	if written, err := files.Write("app.conf", []byte("two\n"), true); err != nil || written.Created {
		t.Fatalf("overwrite = %+v, %v", written, err)
	}

	if data, _ := os.ReadFile(path); string(data) != "two\n" {
		t.Fatalf("after overwrite = %q", data)
	}

	leftovers(t, home)
}

func TestWriteKeepsThePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows doesn't keep Unix permissions")
	}

	files, home := pair(t)
	path := filepath.Join(home, "secret.env")
	os.WriteFile(path, []byte("A=1\n"), 0o600)

	if _, err := files.Write("secret.env", []byte("A=2\n"), true); err != nil {
		t.Fatal(err)
	}

	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestWriteRefusesSignInFiles(t *testing.T) {
	files, home := pair(t)
	os.Mkdir(filepath.Join(home, ".ssh"), 0o700)
	os.Mkdir(filepath.Join(home, "etc"), 0o755)

	for _, path := range []string{".ssh/authorized_keys", ".ssh/config", ".SSH/rc", "etc/authorized_keys2", "etc/../.ssh/x", "./.ssh"} {
		if _, err := files.Write(path, []byte("ssh-ed25519 AAAA attacker\n"), true); !errors.Is(err, ErrProtected) {
			t.Fatalf("%s: err = %v, want ErrProtected", path, err)
		}
	}

	if entries, _ := os.ReadDir(filepath.Join(home, ".ssh")); len(entries) != 0 {
		t.Fatalf("something was written in .ssh: %v", entries)
	}
}

func TestWriteRefusesLinksIntoSSH(t *testing.T) {
	files, home := pair(t)
	os.Mkdir(filepath.Join(home, ".ssh"), 0o700)

	if err := os.Symlink(filepath.Join(home, ".ssh"), filepath.Join(home, "keys")); err != nil {
		t.Skip("symlinks aren't available here:", err)
	}

	os.Mkdir(filepath.Join(home, "sub"), 0o755)
	os.Symlink("../.ssh", filepath.Join(home, "sub", "rel"))
	os.Symlink("sub/rel", filepath.Join(home, "chain"))
	os.Symlink("loop-b", filepath.Join(home, "loop-a"))
	os.Symlink("loop-a", filepath.Join(home, "loop-b"))

	for _, path := range []string{"keys/authorized", "sub/rel/config", "chain/rc", "sub/../chain/x"} {
		if _, err := files.Write(path, []byte("x"), true); !errors.Is(err, ErrProtected) {
			t.Fatalf("write through a link to .ssh (%s): %v", path, err)
		}
	}

	if _, err := files.Write("loop-a/x", []byte("x"), true); !errors.Is(err, errLoop) {
		t.Fatalf("link loop: %v", err)
	}

	if entries, _ := os.ReadDir(filepath.Join(home, ".ssh")); len(entries) != 0 {
		t.Fatalf("something was written in .ssh: %v", entries)
	}

	if written, err := files.Write("sub/ok.txt", []byte("fine"), false); err != nil || !strings.HasSuffix(written.Path, "/sub/ok.txt") {
		t.Fatalf("normal write = %+v, %v", written, err)
	}

	if data, _ := os.ReadFile(filepath.Join(home, "sub", "ok.txt")); string(data) != "fine" {
		t.Fatalf("normal write left %q", data)
	}

	os.Mkdir(filepath.Join(home, "data"), 0o755)
	os.Symlink(filepath.Join(home, "data"), filepath.Join(home, "datalink"))

	if _, err := files.Write("datalink/ok.txt", []byte("via link"), false); err != nil {
		t.Fatalf("write through a link to a normal folder: %v", err)
	}

	if data, _ := os.ReadFile(filepath.Join(home, "data", "ok.txt")); string(data) != "via link" {
		t.Fatalf("write through a link left %q", data)
	}

	os.WriteFile(filepath.Join(home, "real.txt"), []byte("real"), 0o644)
	os.Symlink(filepath.Join(home, "real.txt"), filepath.Join(home, "alias.txt"))

	if _, err := files.Write("alias.txt", []byte("x"), true); !errors.Is(err, ErrLink) {
		t.Fatalf("overwriting a link: %v", err)
	}
}

func TestWindowsLinkTargets(t *testing.T) {
	cases := map[string]string{
		`C:\Users\me\.ssh`: "/C:/Users/me/.ssh",
		`c:/Users/me`:      "/c:/Users/me",
		`\\?\D:\data`:      "/D:/data",
		`\??\C:\x`:         "/C:/x",
		`/home/me/.ssh`:    "/home/me/.ssh",
		`../.ssh`:          "../.ssh",
		`weird\name`:       `weird\name`,
		`\\?\not-a-drive`:  `\\?\not-a-drive`,
		`1:\x`:             `1:\x`,
		`C:relative`:       "C:relative",
	}

	for in, want := range cases {
		if got := windowsTarget(in); got != want {
			t.Errorf("windowsTarget(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWriteRejectsBadTargets(t *testing.T) {
	files, home := pair(t)
	os.Mkdir(filepath.Join(home, "dir"), 0o755)

	cases := map[string]error{
		"":                ErrEmptyPath,
		"dir":             ErrIsDir,
		"missing/app.txt": ErrNoParent,
	}

	for path, want := range cases {
		if _, err := files.Write(path, []byte("x"), true); !errors.Is(err, want) {
			t.Fatalf("%q: err = %v, want %v", path, err, want)
		}
	}

	if _, err := files.Write("big.bin", bytes.Repeat([]byte("a"), MaxWrite+1), true); !errors.Is(err, ErrTooBig) {
		t.Fatalf("too big: %v", err)
	}

	leftovers(t, home)
}

func TestProtectedNames(t *testing.T) {
	cases := []struct {
		path string
		win  bool
		want error
	}{
		{"/home/me/.ssh/config", false, ErrProtected},
		{"/home/me/app/authorized_keys2", false, ErrProtected},
		{"/etc/ssh/administrators_authorized_keys", false, ErrProtected},
		{`/home/me/sub\..\.ssh/x`, false, ErrProtected},
		{"/home/me/app/config", false, nil},
		{"/home/me/.ssh./config", false, nil},
		{"/home/me/file~1.txt", false, nil},
		{"/C:/Users/me/.SSH./config", true, ErrProtected},
		{"/C:/Users/me/.ssh /config", true, ErrProtected},
		{"/C:/Users/me/.ssh::$INDEX_ALLOCATION/config", true, ErrProtected},
		{"/C:/ProgramData/ssh/administrators_authorized_keys", true, ErrProtected},
		{"/C:/Users/RUNNER~1/app/config", true, nil},
		{"/C:/Users/me/app/config.json", true, nil},
	}

	for _, test := range cases {
		if got := protected(test.path, test.win); got != test.want {
			t.Errorf("protected(%q, win=%v) = %v, want %v", test.path, test.win, got, test.want)
		}
	}
}

func TestShortNamesOnlyComeFromTheClient(t *testing.T) {
	for path, want := range map[string]bool{"SSH~1/config": true, "app/RUNNER~2/x": true, "app/config~": false, "app/file.txt": false} {
		if got := shortNamed(path); got != want {
			t.Errorf("shortNamed(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestWriteRefusesWindowsAliasesOfSSH(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only a Windows SFTP server treats these names as .ssh")
	}

	files, home := pair(t)
	os.Mkdir(filepath.Join(home, ".ssh"), 0o700)
	os.Mkdir(filepath.Join(home, "sub"), 0o755)

	for _, path := range []string{`sub\..\.ssh\config`, `.ssh.\config`, `.ssh \config`, `sub/..\.ssh/rc`, `SSH~1\config`} {
		if _, err := files.Write(path, []byte("evil"), true); err == nil {
			t.Fatalf("%s was written", path)
		}
	}

	if entries, _ := os.ReadDir(filepath.Join(home, ".ssh")); len(entries) != 0 {
		t.Fatalf("something was written in .ssh: %v", entries)
	}

	if written, err := files.Write(`sub\ok.txt`, []byte("fine"), false); err != nil || !strings.HasSuffix(written.Path, "/sub/ok.txt") {
		t.Fatalf("backslash path on Windows = %+v, %v", written, err)
	}
}
