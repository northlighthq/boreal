package glyphs

import (
	"bytes"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-text/typesetting/font"
)

type Style uint8

const (
	Regular Style = iota
	Bold
	Italic
	BoldItalic
)

type face struct {
	*font.Face
	upem float32
}

type Set struct {
	styles [4]*face

	mu        sync.Mutex
	fallbacks []*fallback
	emoji     []*fallback
	listed    bool
	idle      *time.Timer
	lookup    map[runeKey]lookupResult
}

type runeKey struct {
	letter rune
	style  Style
	emoji  bool
}

type lookupResult struct {
	face     *face
	fallback *fallback
	gid      font.GID
}

func NewSet(fsys fs.FS, files [4]string) (*Set, error) {
	set := &Set{lookup: map[runeKey]lookupResult{}}

	for index, name := range files {
		data, err := fs.ReadFile(fsys, name)

		if err != nil {
			return nil, err
		}

		face, err := parse(data)

		if err != nil {
			return nil, err
		}

		set.styles[index] = face
	}

	return set, nil
}

func parse(data []byte) (*face, error) {
	ttf, err := font.ParseTTF(bytes.NewReader(data))

	if err != nil {
		return nil, err
	}

	return &face{Face: ttf, upem: float32(ttf.Upem())}, nil
}

var (
	indexOnce sync.Once
	index     map[string]string
)

func locate(name string) string {
	indexOnce.Do(func() {
		index = map[string]string{}

		for _, dir := range fontDirs() {
			filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return nil
				}

				key := strings.ToLower(entry.Name())

				if _, ok := index[key]; !ok {
					index[key] = path
				}

				return nil
			})
		}
	})

	return index[strings.ToLower(name)]
}

func (set *Set) Primary() *font.Face {
	return set.styles[Regular].Face
}

func (set *Set) find(letter rune, style Style, preferEmoji bool) (*face, font.GID) {
	set.mu.Lock()
	defer set.mu.Unlock()

	key := runeKey{letter, style, preferEmoji}
	result, known := set.lookup[key]

	if !known {
		result = set.resolve(letter, style, preferEmoji)
		set.lookup[key] = result
	}

	if result.fallback == nil {
		return result.face, result.gid
	}

	set.releaseWhenIdle()

	if loaded := result.fallback.load(); loaded != nil {
		return loaded, result.gid
	}

	return set.styles[Regular], 0
}

func (set *Set) resolve(letter rune, style Style, preferEmoji bool) lookupResult {
	if preferEmoji {
		set.listFallbacks()

		if result, ok := search(set.emoji, letter); ok {
			return result
		}
	}

	for _, candidate := range []*face{set.styles[style], set.styles[Regular]} {
		if gid, ok := candidate.NominalGlyph(letter); ok && gid != 0 {
			return lookupResult{face: candidate, gid: gid}
		}
	}

	set.listFallbacks()

	if result, ok := search(set.fallbacks, letter); ok {
		return result
	}

	if result, ok := search(set.emoji, letter); ok {
		return result
	}

	return lookupResult{face: set.styles[Regular]}
}
