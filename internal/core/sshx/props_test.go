package sshx

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

func TestModeRoundTrip(t *testing.T) {
	for _, text := range []string{"755", "644", "000", "2775", "4755", "1777", "7777"} {
		mode, ok := ParseMode(text)

		if !ok {
			t.Fatalf("ParseMode(%q) failed", text)
		}

		if got := FormatMode(mode); got != text {
			t.Errorf("FormatMode(ParseMode(%q)) = %q", text, got)
		}
	}

	for _, text := range []string{"", "75", "888", "12345", "rwx"} {
		if _, ok := ParseMode(text); ok {
			t.Errorf("ParseMode(%q) should fail", text)
		}
	}
}

func TestTreeMode(t *testing.T) {
	cases := []struct {
		dir     bool
		current os.FileMode
		want    os.FileMode
	}{
		{true, 0o700, 0o755},
		{false, 0o644, 0o644},
		{false, 0o700, 0o755},
	}

	for _, test := range cases {
		if got := TreeMode(0o755, test.dir, test.current); got != test.want {
			t.Errorf("TreeMode(755, %v, %o) = %o, want %o", test.dir, test.current, got, test.want)
		}
	}
}

func TestNames(t *testing.T) {
	passwd := "root:x:0:0:root:/root:/bin/bash\n# comment\nbroken\ndeploy:x:1000:1000::/home/deploy:/bin/sh\ndup:x:1000:1000::/:/bin/sh\n"
	names := Names{Users: parseIDs(bufio.NewScanner(strings.NewReader(passwd)), 2)}

	if names.User(0) != "root" || names.User(1000) != "deploy" || names.User(42) != "42" {
		t.Fatalf("unexpected users %v", names.Users)
	}

	if id, ok := names.UserID("deploy"); !ok || id != 1000 {
		t.Fatalf("UserID(deploy) = %d, %v", id, ok)
	}

	if id, ok := names.UserID("33"); !ok || id != 33 {
		t.Fatalf("UserID(33) = %d, %v", id, ok)
	}

	if _, ok := names.UserID("nobody"); ok {
		t.Fatal("unknown names must fail")
	}
}
