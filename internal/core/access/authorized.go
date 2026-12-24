package access

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/ssh"
)

const (
	maxFrom        = 32
	maxCommand     = 512
	maxComment     = 120
	expiryDay      = "20060102"
	expiryMinute   = "200601021504"
	commentSuffix  = " (windgate)"
	optFrom        = "from"
	optCommand     = "command"
	optExpiry      = "expiry-time"
	optNoPortFwd   = "no-port-forwarding"
	optNoAgentFwd  = "no-agent-forwarding"
	optNoX11Fwd    = "no-X11-forwarding"
	optNoPTY       = "no-pty"
	optCA          = "cert-authority"
	optPrincipals  = "principals="
	commentMarker  = "#"
	lineSeparator  = "\n"
	optSeparator   = ","
	fieldSeparator = " "
)

var (
	fromPattern   = regexp.MustCompile(`^!?[A-Za-z0-9._:*?/\-\[\]]+$`)
	expiryPattern = regexp.MustCompile(`^\d{8}(\d{4})?$`)

	ErrFrom    = errors.New("each source must be a host name, address or CIDR without spaces, quotes or commas")
	ErrCommand = errors.New("the command can't contain quotes, backslashes or control characters")
	ErrExpiry  = errors.New("the expiry must be a future date written as YYYYMMDD or YYYYMMDDHHMM")
	ErrSeveral = errors.New("this key is on several lines of authorized_keys, so Windgate won't guess which one to change. Edit the file on the server")
)

type Restrictions struct {
	From         []string `json:"from,omitempty" jsonschema:"hosts or networks the key may connect from, like 10.0.0.0/8 or *.example.com"`
	Command      string   `json:"command,omitempty" jsonschema:"the only command this key may run"`
	Expiry       string   `json:"expiry,omitempty" jsonschema:"date after which the key stops working, as YYYYMMDD or YYYYMMDDHHMM in the server's time zone"`
	NoForwarding bool     `json:"noForwarding,omitempty" jsonschema:"block port, agent and X11 forwarding"`
	NoPTY        bool     `json:"noPty,omitempty" jsonschema:"block interactive terminals"`
}

type Entry struct {
	Line        int      `json:"line"`
	Type        string   `json:"type"`
	Fingerprint string   `json:"fingerprint"`
	Comment     string   `json:"comment,omitempty"`
	Options     []string `json:"options,omitempty"`
}

func (limits Restrictions) Validate(now time.Time) error {
	if len(limits.From) > maxFrom {
		return fmt.Errorf("at most %d sources: %w", maxFrom, ErrFrom)
	}

	for _, file := range limits.From {
		if !fromPattern.MatchString(file) {
			return fmt.Errorf("%q: %w", file, ErrFrom)
		}
	}

	if len(limits.Command) > maxCommand || strings.ContainsAny(limits.Command, `"\`) || strings.IndexFunc(limits.Command, unicode.IsControl) >= 0 {
		return ErrCommand
	}

	if limits.Expiry == "" {
		return nil
	}

	if !expiryPattern.MatchString(limits.Expiry) {
		return ErrExpiry
	}

	layout := expiryDay

	if len(limits.Expiry) == len(expiryMinute) {
		layout = expiryMinute
	}

	at, err := time.Parse(layout, limits.Expiry)

	if err != nil || !at.After(now) {
		return ErrExpiry
	}

	return nil
}

func (limits Restrictions) options() []string {
	var out []string

	if len(limits.From) > 0 {
		out = append(out, optFrom+`="`+strings.Join(limits.From, optSeparator)+`"`)
	}

	if limits.Command != "" {
		out = append(out, optCommand+`="`+limits.Command+`"`)
	}

	if limits.Expiry != "" {
		out = append(out, optExpiry+`="`+limits.Expiry+`"`)
	}

	if limits.NoForwarding {
		out = append(out, optNoPortFwd, optNoAgentFwd, optNoX11Fwd)
	}

	if limits.NoPTY {
		out = append(out, optNoPTY)
	}

	return out
}

func Parse(content []byte) []Entry {
	var out []Entry

	for index, line := range strings.Split(string(content), lineSeparator) {
		key, comment, opts, ok := parseLine(line)

		if !ok {
			continue
		}

		out = append(out, Entry{
			Line:        index + 1,
			Type:        key.Type(),
			Fingerprint: ssh.FingerprintSHA256(key),
			Comment:     comment,
			Options:     opts,
		})
	}

	return out
}

func parseLine(line string) (ssh.PublicKey, string, []string, bool) {
	trimmed := strings.TrimSpace(line)

	if trimmed == "" || strings.HasPrefix(trimmed, commentMarker) {
		return nil, "", nil, false
	}

	key, comment, opts, _, err := ssh.ParseAuthorizedKey([]byte(trimmed))

	if err != nil {
		return nil, "", nil, false
	}

	return key, comment, opts, true
}

func cleanComment(text string) string {
	text = strings.Map(func(letter rune) rune {
		if unicode.IsControl(letter) {
			return -1
		}

		return letter
	}, text)
	text = strings.TrimSpace(text)

	if len([]rune(text)) > maxComment {
		text = string([]rune(text)[:maxComment])
	}

	return text + commentSuffix
}

func Line(key ssh.PublicKey, label string, limits Restrictions) string {
	body := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
	line := body + fieldSeparator + cleanComment(label)

	if opts := limits.options(); len(opts) > 0 {
		line = strings.Join(opts, optSeparator) + fieldSeparator + line
	}

	return line
}

func certificateLine(opts []string) bool {
	return slices.ContainsFunc(opts, func(option string) bool {
		return strings.EqualFold(option, optCA) || strings.HasPrefix(strings.ToLower(option), optPrincipals)
	})
}

func userLine(line, fp string) bool {
	key, _, opts, ok := parseLine(line)
	return ok && !certificateLine(opts) && ssh.FingerprintSHA256(key) == fp
}

func Grant(content []byte, key ssh.PublicKey, label string, limits Restrictions, now time.Time) ([]byte, bool, error) {
	if err := limits.Validate(now); err != nil {
		return nil, false, err
	}

	fp := ssh.FingerprintSHA256(key)
	want := Line(key, label, limits)
	lines := strings.Split(string(content), lineSeparator)

	if matches := slices.IndexFunc(lines, func(line string) bool { return userLine(line, fp) }); matches >= 0 {
		if slices.ContainsFunc(lines[matches+1:], func(line string) bool { return userLine(line, fp) }) {
			return nil, false, ErrSeveral
		}
	}

	out := make([]string, 0, len(lines)+1)
	placed := false

	for _, line := range lines {
		if !userLine(line, fp) {
			out = append(out, line)
			continue
		}

		out = append(out, want)
		placed = true
	}

	if !placed {
		for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
			out = out[:len(out)-1]
		}

		out = append(out, want, "")
	}

	next := []byte(strings.Join(out, lineSeparator))
	return next, !bytes.Equal(next, content), nil
}

func Revoke(content []byte, fingerprint string) ([]byte, int) {
	lines := strings.Split(string(content), lineSeparator)
	kept := slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return userLine(line, fingerprint) })

	return []byte(strings.Join(kept, lineSeparator)), len(lines) - len(kept)
}
