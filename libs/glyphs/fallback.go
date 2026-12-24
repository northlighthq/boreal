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

func (fallback *fallback) lookup(letter rune) (font.GID, bool) {
	if !fallback.probed {
		fallback.probed = true
		fallback.characters = readCharacters(fallback.path)
	}

	if fallback.characters == nil {
		return 0, false
	}

	gid, ok := fallback.characters.Lookup(letter)
	return gid, ok && gid != 0
}

func (fallback *fallback) load() *face {
	if fallback.loaded != nil {
		return fallback.loaded
	}

	file, err := os.Open(fallback.path)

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

	fallback.loaded = &face{Face: font.NewFace(parsed), upem: float32(parsed.Upem())}
	return fallback.loaded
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

func (set *Set) listFallbacks() {
	if set.listed {
		return
	}

	set.listed = true
	set.fallbacks = installed(fallbackFiles)
	set.emoji = installed(emojiFiles)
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

func (set *Set) releaseWhenIdle() {
	if set.idle == nil {
		set.idle = time.AfterFunc(idleFallback, set.releaseFallbacks)
		return
	}

	set.idle.Reset(idleFallback)
}

func (set *Set) releaseFallbacks() {
	set.mu.Lock()
	defer set.mu.Unlock()

	for _, group := range [][]*fallback{set.fallbacks, set.emoji} {
		for _, candidate := range group {
			candidate.loaded = nil
		}
	}
}
