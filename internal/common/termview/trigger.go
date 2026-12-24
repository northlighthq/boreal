package termview

import (
	"bytes"

	"gioui.org/io/key"
	"github.com/northlighthq/vt/input"
)

const maxWord = 64

func (view *View) typeText(text string) {
	if view.Transform != nil {
		text = view.Transform(text)
	}

	if view.Expand == nil {
		view.send([]byte(text))
		return
	}

	var out []byte

	for _, letter := range text {
		switch {
		case letter == ' ' || letter == '\t':
			if exp, ok := view.expandWord(); ok {
				view.send(out)
				view.send(exp)
				out = nil
				continue
			}

			view.word = view.word[:0]
		case letter < ' ' || letter == 0x7f:
			view.word = view.word[:0]
		case len(view.word) < maxWord:
			view.word = append(view.word, letter)
		default:
			view.word = view.word[:0]
		}

		out = append(out, string(letter)...)
	}

	view.send(out)
}

func (view *View) expandWord() ([]byte, bool) {
	if view.Expand == nil || len(view.word) < 2 {
		return nil, false
	}

	cmd, ok := view.Expand(string(view.word))

	if !ok {
		return nil, false
	}

	erase := bytes.Repeat(input.EncodeKey(input.KeyBackspace, 0, view.modes), len(view.word))
	view.word = view.word[:0]
	return append(erase, cmd...), true
}

func (view *View) trackKey(keyEvent key.Event) bool {
	switch {
	case keyEvent.Name == key.NameTab && keyEvent.Modifiers == 0:
		if exp, ok := view.expandWord(); ok {
			view.send(exp)
			return true
		}

		view.word = view.word[:0]
	case keyEvent.Name == key.NameDeleteBackward && keyEvent.Modifiers == 0:
		if count := len(view.word); count > 0 {
			view.word = view.word[:count-1]
		}
	default:
		_, special := specialKeys[keyEvent.Name]

		if special || keyEvent.Modifiers.Contain(key.ModCtrl) || keyEvent.Modifiers.Contain(key.ModAlt) || keyEvent.Modifiers.Contain(key.ModCommand) {
			view.word = view.word[:0]
		}
	}

	return false
}
