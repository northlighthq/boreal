//go:build linux && !android

package urlhandler

import "testing"

func TestQuoteExecEscapesDesktopEntrySpecials(t *testing.T) {
	cases := map[string]string{
		"/opt/Windgate/windgate":        `"/opt/Windgate/windgate"`,
		"/home/a b/Windgate.AppImage": `"/home/a b/Windgate.AppImage"`,
		`/tmp/$x"y`:                 `"/tmp/\\$x\\"y"`,
		`/tmp/back\slash`:           `"/tmp/back\\\\slash"`,
	}

	for in, want := range cases {
		if got := quoteExec(in); got != want {
			t.Errorf("quoteExec(%q) = %s, want %s", in, got, want)
		}
	}
}
