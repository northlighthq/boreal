package ui

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/core/vault"
)

func Sentence(err error) string {
	text := strings.TrimSpace(err.Error())

	if text == "" {
		return text
	}

	letter, count := utf8.DecodeRuneInString(text)
	text = string(unicode.ToUpper(letter)) + text[count:]

	if !strings.HasSuffix(text, ".") && !strings.HasSuffix(text, "?") && !strings.HasSuffix(text, "!") {
		text += "."
	}

	return text
}

func PasswordField(err error, password, repeat *widget.Editor) *widget.Editor {
	if errors.Is(err, vault.ErrMismatch) {
		return repeat
	}

	return password
}
