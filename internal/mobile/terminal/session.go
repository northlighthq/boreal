package terminal

import (
	"time"

	"github.com/northlighthq/vt/input"

	"github.com/northlighthq/windgate/internal/common/termview"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/mobile/ui"
)

type Host interface {
	ui.Host
	Sessions() []*Session
	Close(entry *Session)
	Open(entry *Session)
}

type Session struct {
	Sess   *session.Session
	View   *termview.View
	Host   vault.Host
	Opened time.Time
	ctrl   bool
	alt    bool
}

func NewSession(sess *session.Session, view *termview.View, host vault.Host) *Session {
	entry := &Session{Sess: sess, View: view, Host: host, Opened: time.Now()}
	view.Transform = entry.transform
	return entry
}

func (entry *Session) State() session.State {
	st, _ := entry.Sess.State()
	return st
}

func (entry *Session) Err() error {
	_, err := entry.Sess.State()
	return err
}

func (entry *Session) mods() input.Mod {
	var mod input.Mod

	if entry.ctrl {
		mod |= input.ModCtrl
	}

	if entry.alt {
		mod |= input.ModAlt
	}

	entry.ctrl, entry.alt = false, false
	return mod
}

func (entry *Session) transform(text string) string {
	if !entry.ctrl && !entry.alt {
		return text
	}

	rs := []rune(text)

	if len(rs) == 0 {
		return text
	}

	ctrl, alt := entry.ctrl, entry.alt
	entry.ctrl, entry.alt = false, false
	first := string(rs[0])

	if ctrl {
		if letter, ok := controlChar(rs[0]); ok {
			first = string(letter)
		}
	}

	if alt {
		first = "\x1b" + first
	}

	return first + string(rs[1:])
}

func controlChar(letter rune) (rune, bool) {
	switch {
	case letter >= 'a' && letter <= 'z':
		return letter - 'a' + 1, true
	case letter >= 'A' && letter <= 'Z':
		return letter - 'A' + 1, true
	case letter == '@' || letter == ' ' || letter == '2':
		return 0, true
	case letter == '[' || letter == '3':
		return 0x1b, true
	case letter == '\\' || letter == '4':
		return 0x1c, true
	case letter == ']' || letter == '5':
		return 0x1d, true
	case letter == '^' || letter == '6':
		return 0x1e, true
	case letter == '_' || letter == '7' || letter == '-':
		return 0x1f, true
	case letter == '?' || letter == '8':
		return 0x7f, true
	}

	return 0, false
}
