package session

import (
	"regexp"
	"sync"

	"github.com/northlighthq/vt/parser"
)

const maxTriggerLine = 4096

type Rule struct {
	ID string
	Re *regexp.Regexp
}

type hit struct {
	rule Rule
	line string
}

type lineMatcher struct {
	mu       sync.Mutex
	rules    []Rule
	on       func(Rule, string)
	parser   *parser.Parser
	line     []rune
	cr       bool
	wasTyped bool
	fired    map[string]struct{}
	hits     []hit
}

func (session *Session) SetTriggers(rules []Rule, on func(Rule, string)) {
	session.matcher.set(rules, on)
}

func (matcher *lineMatcher) set(rules []Rule, on func(Rule, string)) {
	matcher.mu.Lock()
	defer matcher.mu.Unlock()

	matcher.rules, matcher.on = rules, on

	if matcher.parser == nil {
		matcher.parser = parser.New(matcher)
		matcher.fired = map[string]struct{}{}
	}
}

func (matcher *lineMatcher) typed() {
	matcher.mu.Lock()
	defer matcher.mu.Unlock()

	matcher.wasTyped = true
}

func (matcher *lineMatcher) feed(data []byte) {
	matcher.mu.Lock()

	if len(matcher.rules) == 0 {
		matcher.mu.Unlock()
		return
	}

	matcher.parser.Feed(data)
	matcher.check()
	hits, on := matcher.hits, matcher.on
	matcher.hits = nil
	matcher.mu.Unlock()

	for _, hit := range hits {
		on(hit.rule, hit.line)
	}
}

func (matcher *lineMatcher) check() {
	if matcher.wasTyped || len(matcher.line) == 0 {
		return
	}

	line := string(matcher.line)

	for _, rule := range matcher.rules {
		if _, ok := matcher.fired[rule.ID]; ok || !rule.Re.MatchString(line) {
			continue
		}

		matcher.fired[rule.ID] = struct{}{}
		matcher.hits = append(matcher.hits, hit{rule: rule, line: line})
	}
}

func (matcher *lineMatcher) restart() {
	matcher.line = matcher.line[:0]
	matcher.cr = false
	clear(matcher.fired)
}

func (matcher *lineMatcher) Print(letter rune) {
	if matcher.cr {
		matcher.restart()
	}

	if len(matcher.line) < maxTriggerLine {
		matcher.line = append(matcher.line, letter)
	}
}

func (matcher *lineMatcher) Execute(value byte) {
	switch value {
	case '\n':
		matcher.check()
		matcher.restart()
		matcher.wasTyped = false
	case '\r':
		matcher.cr = true
	case '\b':
		if count := len(matcher.line); count > 0 && !matcher.cr {
			matcher.line = matcher.line[:count-1]
		}
	case '\t':
		matcher.Print(' ')
	}
}

func (matcher *lineMatcher) CSI(*parser.Params, []byte, byte) {}

func (matcher *lineMatcher) ESC([]byte, byte) {}

func (matcher *lineMatcher) OSC([]byte) {}
