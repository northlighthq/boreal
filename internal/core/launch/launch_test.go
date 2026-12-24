package launch

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		args             []string
		ok               bool
		kind, user, addr string
		port             int
		dir              string
	}{
		{[]string{"ssh://deploy@example.com:2222"}, true, KindSSH, "deploy", "example.com", 2222, ""},
		{[]string{"ssh://root;fingerprint=SHA256-abc@10.0.0.5"}, true, KindSSH, "root", "10.0.0.5", 22, ""},
		{[]string{"ssh://[2001:db8::1]:22"}, true, KindSSH, "", "2001:db8::1", 22, ""},
		{[]string{"sftp://me@files.example.com/var/log"}, true, KindSFTP, "me", "files.example.com", 22, "/var/log"},
		{[]string{"sftp://me@files.example.com/"}, true, KindSFTP, "me", "files.example.com", 22, ""},
		{[]string{"ssh", "-p", "2200", "admin@db"}, true, KindSSH, "admin", "db", 2200, ""},
		{[]string{"ssh", "web:2201"}, true, KindSSH, "", "web", 2201, ""},
		{[]string{"sftp", "-P", "2022", "u@h:/srv/www"}, true, KindSFTP, "u", "h", 2022, "/srv/www"},
		{[]string{"sftp", "u@[fe80::1]:/tmp"}, true, KindSFTP, "u", "fe80::1", 22, "/tmp"},
		{[]string{"ssh://host:99999"}, false, "", "", "", 0, ""},
		{[]string{"http://example.com"}, false, "", "", "", 0, ""},
		{[]string{"--debug"}, false, "", "", "", 0, ""},
		{nil, false, "", "", "", 0, ""},
	}

	for _, test := range cases {
		request, ok := Parse(test.args)

		if ok != test.ok {
			t.Errorf("Parse(%q) ok = %v", test.args, ok)
			continue
		}

		if !ok {
			continue
		}

		if request.Kind != test.kind || request.Host.Username != test.user || request.Host.Address != test.addr || request.Host.Port != test.port || request.Dir != test.dir {
			t.Errorf("Parse(%q) = %+v %q", test.args, request.Host, request.Dir)
		}
	}
}

func TestParseMenuFlags(t *testing.T) {
	cases := []struct {
		args         []string
		ok           bool
		kind, hostID string
	}{
		{[]string{FlagHost, "a1b2"}, true, KindSSH, "a1b2"},
		{[]string{FlagSFTP, "a1b2"}, true, KindSFTP, "a1b2"},
		{[]string{FlagHost}, false, "", ""},
		{[]string{FlagTerminal}, true, KindTerminal, ""},
		{[]string{FlagLock}, true, KindLock, ""},
	}

	for _, test := range cases {
		request, ok := Parse(test.args)

		if ok != test.ok || request.Kind != test.kind || request.HostID != test.hostID {
			t.Errorf("Parse(%q) = %+v %v, want %q %q %v", test.args, request, ok, test.kind, test.hostID, test.ok)
		}
	}
}
