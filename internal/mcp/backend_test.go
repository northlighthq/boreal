package mcp

import (
	"testing"

	"github.com/northlighthq/windgate/internal/core/sshx"
)

func TestHostKeysAreNeverAccepted(t *testing.T) {
	for _, changed := range []bool{false, true} {
		var check keyCheck

		if check.reject(sshx.HostKeyInfo{Changed: changed}) {
			t.Fatalf("a host key was accepted (changed=%v)", changed)
		}
	}
}

func TestChangedHostKeyIsReportedAsChanged(t *testing.T) {
	var check keyCheck

	if check.err() != errNewHostKey {
		t.Fatalf("unknown key: %v", check.err())
	}

	check.reject(sshx.HostKeyInfo{Changed: true})
	check.reject(sshx.HostKeyInfo{})

	if check.err() != errHostKeyMoved {
		t.Fatalf("changed key: %v", check.err())
	}
}
