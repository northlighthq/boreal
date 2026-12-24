package termview

import (
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/northlighthq/vt"
)

var referencePattern = regexp.MustCompile(strings.Join([]string{
	`(\bhttps?://[^\s"'<>()\[\]]+)`,
	`(\b(?:\d{1,3}\.){3}\d{1,3}(?:/\d{1,2})?(?::\d{1,5})?\b|\b(?:[0-9a-fA-F]{1,4}:){3,7}[0-9a-fA-F]{1,4}\b|::1\b)`,
	`(\b\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2})?)?\b|\b\d{2}:\d{2}:\d{2}\b)`,
	`((?i)\b(?:errors?|err|failed|failure|fatal|denied|refused|panic|critical|crit|timeout|timed out|unreachable|killed|not found)\b)`,
	`((?i)\b(?:warn|warning|warnings|deprecated|retrying)\b)`,
	`((?i)\b(?:ok|success|successful|succeeded|done|passed|active|running|enabled|connected|listening|up to date)\b)`,
	`((?:^|[\s=:])(?:~|\.{1,2})?/[\w.@+-]+(?:/[\w.@+-]*)+)`,
}, "|"))

var referenceColors = []uint8{urlColor, addressColor, dateColor, badColor, warningColor, goodColor, pathColor}

func referenceFindings(text string) []finding {
	var found []finding

	for _, match := range referencePattern.FindAllStringSubmatchIndex(text, -1) {
		for group, color := range referenceColors {
			start, end := match[2*group+2], match[2*group+3]

			if start < 0 {
				continue
			}

			if color == pathColor {
				start = end - len(strings.TrimLeft(text[start:end], pathLead))
			}

			found = append(found, finding{start: start, end: end, color: vt.Indexed(color)})
		}
	}

	return found
}

func TestPatternsMatchTheReference(t *testing.T) {
	pieces := []string{
		" ", " ", " ", ":", "::1", "::", ".", "/", "=", "-", "~", "_", "x", "é", "漢", "\t", "[", "\"", "http://", "https://a.b/c?d=e", "h",
		"10.0.0.1", "10.0", "1.2.3.4/24", ":8080", "fe80:", "a:b:c:d", "12", "2026-12-24", "T10:20", " 10:20:30", "10:20:30",
		"error", "Errors", "ERR", "timed out", "timed", " out", "not found", "NOT", "up to date", "up to", "warnings", "ok", "Done",
		"successfully", "unreachable", "connected", "/var/log", "/etc/", "../a/b", "./x/y", "~/bin/z",
	}
	random := rand.New(rand.NewPCG(5, 6))

	for range 60_000 {
		var text strings.Builder

		for range 1 + random.IntN(9) {
			text.WriteString(pieces[random.IntN(len(pieces))])
		}

		if got, want := findPatterns(nil, text.String()), referenceFindings(text.String()); !slices.Equal(got, want) {
			t.Fatalf("%q: got %v, want %v", text.String(), got, want)
		}
	}
}
