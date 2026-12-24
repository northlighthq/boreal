package session

import (
	"regexp"
	"slices"
	"testing"
)

type fired struct {
	id, line string
}

func newMatcher(t *testing.T, patterns ...string) (*lineMatcher, *[]fired) {
	t.Helper()
	var got []fired
	rules := make([]Rule, len(patterns))

	for index, pattern := range patterns {
		rules[index] = Rule{ID: pattern, Re: regexp.MustCompile(pattern)}
	}

	matcher := &lineMatcher{}
	matcher.set(rules, func(rule Rule, line string) { got = append(got, fired{rule.ID, line}) })
	return matcher, &got
}

func TestTriggersMatchOutputLines(t *testing.T) {
	matcher, got := newMatcher(t, "ERROR", "done")

	matcher.feed([]byte("starting\r\n\x1b[31mERR"))
	matcher.feed([]byte("OR\x1b[0m: disk full\r\nall done\r\n"))

	want := []fired{{"ERROR", "ERROR: disk full"}, {"done", "all done"}}

	if !slices.Equal(*got, want) {
		t.Fatalf("got %q, want %q", *got, want)
	}
}

func TestTriggersFirePromptsOnce(t *testing.T) {
	matcher, got := newMatcher(t, "(?i)password:")

	matcher.feed([]byte("[sudo] password: "))
	matcher.feed([]byte(" "))
	matcher.feed([]byte("\r\n"))

	if len(*got) != 1 {
		t.Fatalf("a prompt without a newline should fire once, got %q", *got)
	}
}

func TestTriggersSkipTypedLines(t *testing.T) {
	matcher, got := newMatcher(t, "ERROR")

	matcher.feed([]byte("$ "))
	matcher.typed()
	matcher.feed([]byte("grep ERROR app.log\r\n"))
	matcher.feed([]byte("ERROR: failed\r\n"))

	want := []fired{{"ERROR", "ERROR: failed"}}

	if !slices.Equal(*got, want) {
		t.Fatalf("the echo of a typed command should not fire, got %q", *got)
	}
}

func TestTriggersFollowOverwrittenLines(t *testing.T) {
	matcher, got := newMatcher(t, "100%")

	matcher.feed([]byte("10%\r50%\r100%\r\n"))
	matcher.feed([]byte("ab\bc\r\n"))

	if !slices.Equal(*got, []fired{{"100%", "100%"}}) {
		t.Fatalf("got %q", *got)
	}

	if len(matcher.line) != 0 {
		t.Fatalf("the line should be empty after a newline, got %q", string(matcher.line))
	}
}

func TestTriggersOffWithoutRules(t *testing.T) {
	matcher, got := newMatcher(t)

	matcher.feed([]byte("ERROR\r\n"))

	if len(*got) != 0 || len(matcher.line) != 0 {
		t.Fatal("with no rules nothing should be parsed")
	}
}
