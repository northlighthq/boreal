package termview

import (
	"regexp"
	"strings"

	"github.com/northlighthq/vt"
)

const (
	urlColor     = 12
	addressColor = 14
	dateColor    = 13
	badColor     = 9
	warningColor = 11
	goodColor    = 10
	pathColor    = 4
)

const pathLead = " \t=:"

const longestKeyword = 11

var (
	urlPattern     = regexp.MustCompile(`^https?://[^\s"'<>()\[\]]+`)
	addressPattern = regexp.MustCompile(`^(?:(?:\d{1,3}\.){3}\d{1,3}(?:/\d{1,2})?(?::\d{1,5})?\b|(?:[0-9a-fA-F]{1,4}:){3,7}[0-9a-fA-F]{1,4}\b)`)
	datePattern    = regexp.MustCompile(`^(?:\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2})?)?\b|\d{2}:\d{2}:\d{2}\b)`)
	pathPattern    = regexp.MustCompile(`^(?:^|[\s=:])(?:~|\.{1,2})?/[\w.@+-]+(?:/[\w.@+-]*)+`)
)

var keywords = map[string]uint8{
	"error": badColor, "errors": badColor, "err": badColor, "failed": badColor, "failure": badColor, "fatal": badColor,
	"denied": badColor, "refused": badColor, "panic": badColor, "critical": badColor, "crit": badColor, "timeout": badColor,
	"unreachable": badColor, "killed": badColor,
	"warn": warningColor, "warning": warningColor, "warnings": warningColor, "deprecated": warningColor, "retrying": warningColor,
	"ok": goodColor, "success": goodColor, "successful": goodColor, "succeeded": goodColor, "done": goodColor, "passed": goodColor,
	"active": goodColor, "running": goodColor, "enabled": goodColor, "connected": goodColor, "listening": goodColor,
}

var phrases = map[string]struct {
	rest  string
	color uint8
}{
	"timed": {" out", badColor},
	"not":   {" found", badColor},
	"up":    {" to date", goodColor},
}

type finding struct {
	start, end int
	color      vt.Color
}

func findPatterns(found []finding, text string) []finding {
	for at := 0; at < len(text); {
		start, end, color := patternAt(text, at)

		if end == 0 {
			at++
			continue
		}

		found = append(found, finding{start: start, end: end, color: vt.Indexed(color)})
		at = end
	}

	return found
}

func patternAt(text string, at int) (start, end int, color uint8) {
	letter := text[at]

	if isWordByte(letter) {
		if at > 0 && isWordByte(text[at-1]) {
			return 0, 0, 0
		}

		return wordPattern(text, at)
	}

	if letter == ':' && strings.HasPrefix(text[at:], "::1") && (at+3 == len(text) || !isWordByte(text[at+3])) {
		return at, at + 3, addressColor
	}

	if !startsPath(letter, at) {
		return 0, 0, 0
	}

	match := pathPattern.FindStringIndex(text[at:])

	if match == nil {
		return 0, 0, 0
	}

	end = at + match[1]
	return end - len(strings.TrimLeft(text[at:end], pathLead)), end, pathColor
}

func startsPath(letter byte, at int) bool {
	switch letter {
	case ' ', '\t', '\n', '\f', '\r', '=', ':':
		return true
	case '~', '.', '/':
		return at == 0
	}

	return false
}

func wordPattern(text string, at int) (start, end int, color uint8) {
	rest := text[at:]

	if strings.HasPrefix(rest, "http") {
		if match := urlPattern.FindStringIndex(rest); match != nil {
			return at, at + match[1], urlColor
		}
	}

	if mayBeAddress(rest) {
		if match := addressPattern.FindStringIndex(rest); match != nil {
			return at, at + match[1], addressColor
		}
	}

	if mayBeDate(rest) {
		if match := datePattern.FindStringIndex(rest); match != nil {
			return at, at + match[1], dateColor
		}
	}

	if length, color := keywordAt(rest); length > 0 {
		return at, at + length, color
	}

	return 0, 0, 0
}

func mayBeAddress(text string) bool {
	for index := range min(len(text), 5) {
		switch letter := text[index]; {
		case letter == '.' || letter == ':':
			return index > 0
		case !isHexDigit(letter):
			return false
		}
	}

	return false
}

func mayBeDate(text string) bool {
	return len(text) >= 8 && isDigit(text[0]) && (text[2] == ':' || text[4] == '-')
}

func keywordAt(text string) (length int, color uint8) {
	var lowered [longestKeyword]byte

	for length < len(text) && isWordByte(text[length]) {
		if length == longestKeyword {
			return 0, 0
		}

		lowered[length] = lower(text[length])
		length++
	}

	if color, ok := keywords[string(lowered[:length])]; ok {
		return length, color
	}

	phrase, ok := phrases[string(lowered[:length])]
	end := length + len(phrase.rest)

	if !ok || end > len(text) || !strings.EqualFold(text[length:end], phrase.rest) || (end < len(text) && isWordByte(text[end])) {
		return 0, 0
	}

	return end, phrase.color
}

func lower(letter byte) byte {
	if letter >= 'A' && letter <= 'Z' {
		return letter + 'a' - 'A'
	}

	return letter
}

func isDigit(letter byte) bool {
	return letter >= '0' && letter <= '9'
}

func isHexDigit(letter byte) bool {
	return isDigit(letter) || (letter >= 'a' && letter <= 'f') || (letter >= 'A' && letter <= 'F')
}

func isWordByte(letter byte) bool {
	return isDigit(letter) || letter == '_' || (letter >= 'a' && letter <= 'z') || (letter >= 'A' && letter <= 'Z')
}
