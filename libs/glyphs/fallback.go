package glyphs

import (
	"errors"
	"os"
	"time"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

const idleFallback = 20 * time.Second

var errNoFont = errors.New("glyphs: the file has no fonts")

type fallback struct {
	path       string
	characters font.Cmap
	probed     bool
	loaded     *face
}

func search(candidates []*fallback, letter rune) (lookupResult, bool) {
	for _, candidate := range candidates {
		if gid, ok := candidate.lookup(letter); ok {
			return lookupResult{fallback: candidate, gid: gid}, true
		}
	}

	return lookupResult{}, false
}

func (f *fallback) lookup(letter rune) (font.GID, bool) {
	if !f.probed {
		f.probed = true
		f.characters = readCharacters(f.path)
	}

	if f.characters == nil {
		return 0, false
	}

	gid, ok := f.characters.Lookup(letter)
	return gid, ok && gid != 0
}

func (f *fallback) load() *face {
	if f.loaded != nil {
		return f.loaded
	}

	file, err := os.Open(f.path)

	if err != nil {
		return nil
	}

	defer file.Close()

	loader, err := firstFont(file)

	if err != nil {
		return nil
	}

	parsed, err := font.NewFont(loader)

	if err != nil {
		return nil
	}

	f.loaded = &face{Face: font.NewFace(parsed), upem: float32(parsed.Upem())}
	return f.loaded
}

func firstFont(file *os.File) (*opentype.Loader, error) {
	loaders, err := opentype.NewLoaders(file)

	if err != nil {
		return nil, err
	}

	if len(loaders) == 0 {
		return nil, errNoFont
	}

	return loaders[0], nil
}

func readCharacters(path string) font.Cmap {
	file, err := os.Open(path)

	if err != nil {
		return nil
	}

	defer file.Close()

	loader, err := firstFont(file)

	if err != nil {
		return nil
	}

	raw, err := loader.RawTable(opentype.MustNewTag("cmap"))

	if err != nil {
		return nil
	}

	table, _, err := tables.ParseCmap(raw)

	if err != nil {
		return nil
	}

	raw, _ = loader.RawTable(opentype.MustNewTag("OS/2"))
	os2, _, _ := tables.ParseOs2(raw)
	characters, _, err := font.ProcessCmap(table, os2.FontPage())

	if err != nil {
		return nil
	}

	return characters
}

func (s *Set) listFallbacks() {
	if s.listed {
		return
	}

	s.listed = true
	s.fallbacks = installed(fallbackFiles)
	s.emoji = installed(emojiFiles)
}

func installed(names []string) []*fallback {
	var found []*fallback

	for _, name := range names {
		if path := locate(name); path != "" {
			found = append(found, &fallback{path: path})
		}
	}

	return found
}

func (s *Set) releaseWhenIdle() {
	if s.idle == nil {
		s.idle = time.AfterFunc(idleFallback, s.releaseFallbacks)
		return
	}

	s.idle.Reset(idleFallback)
}

func (s *Set) releaseFallbacks() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, group := range [][]*fallback{s.fallbacks, s.emoji} {
		for _, candidate := range group {
			candidate.loaded = nil
		}
	}
}
