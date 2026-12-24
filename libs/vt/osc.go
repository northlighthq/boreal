package vt

import (
	"bytes"
	"encoding/base64"
	"net/url"
)

const (
	maxLinks   = 16384
	maxLinkLen = 2048
)

func WithClipboard(fn func(text string)) Option {
	return func(terminal *Terminal) {
		terminal.onClipboard = fn
	}
}

func (terminal *Terminal) setLink(data []byte) {
	_, uri, ok := bytes.Cut(data, []byte{';'})

	if !ok || len(uri) == 0 || len(uri) > maxLinkLen {
		terminal.cur.pen.Link = 0
		return
	}

	text := string(uri)

	if terminal.linkIDs == nil {
		terminal.linkIDs = map[string]uint16{}
	}

	id, ok := terminal.linkIDs[text]

	if !ok {
		if len(terminal.links) >= maxLinks {
			terminal.cur.pen.Link = 0
			return
		}

		terminal.links = append(terminal.links, text)
		id = uint16(len(terminal.links))
		terminal.linkIDs[text] = id
	}

	terminal.cur.pen.Link = id
}

func (terminal *Terminal) Link(id uint16) string {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()

	if id == 0 || int(id) > len(terminal.links) {
		return ""
	}

	return terminal.links[id-1]
}

func (terminal *Terminal) setCwd(data string) {
	link, err := url.Parse(data)

	if err != nil || link.Scheme != "file" {
		return
	}

	terminal.cwdHost, terminal.cwdPath = link.Host, link.Path
}

func (terminal *Terminal) Cwd() (host, path string) {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()

	return terminal.cwdHost, terminal.cwdPath
}

func (terminal *Terminal) setClipboard(data []byte) {
	_, payload, ok := bytes.Cut(data, []byte{';'})

	if !ok || terminal.onClipboard == nil || string(payload) == "?" {
		return
	}

	text, err := base64.StdEncoding.DecodeString(string(payload))

	if err != nil {
		return
	}

	terminal.onClipboard(string(text))
}
