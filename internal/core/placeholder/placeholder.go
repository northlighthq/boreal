package placeholder

import (
	"strings"
)

const (
	openTag   = "{{"
	closeTag  = "}}"
	askPrefix = "ask:"
)

const (
	nameHost  = "host"
	nameUser  = "user"
	namePort  = "port"
	nameLabel = "label"
)

type Values struct {
	Host  string
	User  string
	Port  string
	Label string
}

type token struct {
	start, end int
	name       string
	ask        string
}

func scan(cmd string) []token {
	var out []token

	for index := 0; index < len(cmd); {
		size := strings.Index(cmd[index:], openTag)

		if size < 0 {
			break
		}

		size += index
		end := strings.Index(cmd[size+len(openTag):], closeTag)

		if end < 0 {
			break
		}

		end += size + len(openTag)
		inner := strings.TrimSpace(cmd[size+len(openTag) : end])
		found := token{start: size, end: end + len(closeTag)}

		switch {
		case len(inner) > len(askPrefix) && strings.EqualFold(inner[:len(askPrefix)], askPrefix):
			found.ask = strings.TrimSpace(inner[len(askPrefix):])
		default:
			found.name = strings.ToLower(inner)
		}

		if found.ask != "" || known(found.name) {
			out = append(out, found)
			index = found.end
			continue
		}

		index = size + 1
	}

	return out
}

func known(name string) bool {
	switch name {
	case nameHost, nameUser, namePort, nameLabel:
		return true
	}

	return false
}

func Asks(cmd string) []string {
	var out []string
	seen := map[string]struct{}{}

	for _, token := range scan(cmd) {
		if token.ask == "" {
			continue
		}

		if _, ok := seen[token.ask]; ok {
			continue
		}

		seen[token.ask] = struct{}{}
		out = append(out, token.ask)
	}

	return out
}

func UsesHost(cmd string) bool {
	for _, token := range scan(cmd) {
		if token.name != "" {
			return true
		}
	}

	return false
}

func Fill(cmd string, values Values, answers map[string]string) string {
	tokens := scan(cmd)

	if len(tokens) == 0 {
		return cmd
	}

	var text strings.Builder
	last := 0

	for _, token := range tokens {
		text.WriteString(cmd[last:token.start])
		last = token.end

		if token.ask != "" {
			text.WriteString(answers[token.ask])
			continue
		}

		switch token.name {
		case nameHost:
			text.WriteString(values.Host)
		case nameUser:
			text.WriteString(values.User)
		case namePort:
			text.WriteString(values.Port)
		case nameLabel:
			text.WriteString(values.Label)
		}
	}

	text.WriteString(cmd[last:])
	return text.String()
}
