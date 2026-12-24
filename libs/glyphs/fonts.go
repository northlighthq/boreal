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
	r     rune
	style Style
	emoji bool
}

type lookupResult struct {
	face     *face
	fallback *fallback
	gid      font.GID
}

func NewSet(fsys fs.FS, files [4]string) (*Set, error) {
	s := &Set{lookup: map[runeKey]lookupResult{}}

	for i, name := range files {
		b, err := fs.ReadFile(fsys, name)

		if err != nil {
			return nil, err
		}

		f, err := parse(b)

		if err != nil {
			return nil, err
		}

		s.styles[i] = f
	}

	return s, nil
}

func parse(b []byte) (*face, error) {
	f, err := font.ParseTTF(bytes.NewReader(b))

	if err != nil {
		return nil, err
	}

	return &face{Face: f, upem: float32(f.Upem())}, nil
}

var (
	indexOnce sync.Once
	index     map[string]string
)

func locate(name string) string {
	indexOnce.Do(func() {
		index = map[string]string{}

		for _, dir := range fontDirs() {
			filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}

				key := strings.ToLower(d.Name())

				if _, ok := index[key]; !ok {
					index[key] = path
				}

				return nil
			})
		}
	})

	return index[strings.ToLower(name)]
}

func (s *Set) Primary() *font.Face {
	return s.styles[Regular].Face
}

func (s *Set) find(letter rune, style Style, preferEmoji bool) (*face, font.GID) {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := runeKey{letter, style, preferEmoji}
	result, known := s.lookup[key]

	if !known {
		result = s.resolve(letter, style, preferEmoji)
		s.lookup[key] = result
	}

	if result.fallback == nil {
		return result.face, result.gid
	}

	s.releaseWhenIdle()

	if loaded := result.fallback.load(); loaded != nil {
		return loaded, result.gid
	}

	return s.styles[Regular], 0
}

func (s *Set) resolve(letter rune, style Style, preferEmoji bool) lookupResult {
	if preferEmoji {
		s.listFallbacks()

		if result, ok := search(s.emoji, letter); ok {
			return result
		}
	}

	for _, candidate := range []*face{s.styles[style], s.styles[Regular]} {
		if gid, ok := candidate.NominalGlyph(letter); ok && gid != 0 {
			return lookupResult{face: candidate, gid: gid}
		}
	}

	s.listFallbacks()

	if result, ok := search(s.fallbacks, letter); ok {
		return result
	}

	if result, ok := search(s.emoji, letter); ok {
		return result
	}

	return lookupResult{face: s.styles[Regular]}
}
