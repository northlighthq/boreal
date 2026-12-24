package glyphs

import (
	"unicode/utf8"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

const anyDigit = '5'

type gidKey struct {
	gid   font.GID
	style Style
}

var english = language.NewLanguage("en")

func (cache *Cache) styleFace(style Style) *face {
	if face := cache.set.styles[style]; face != nil {
		return face
	}

	return cache.set.styles[Regular]
}

func (cache *Cache) Ligatures(text []rune, style Style) []font.GID {
	cache.ligMu.Lock()
	defer cache.ligMu.Unlock()

	cache.pattern = appendPattern(cache.pattern[:0], text)
	gids := cache.shaped(cache.pattern, style)

	for index, gid := range gids {
		if gid != 0 && cache.pattern[index] != text[index] {
			return cache.shaped(text, style)
		}
	}

	return gids
}

func appendPattern(pattern, text []rune) []rune {
	for _, letter := range text {
		if letter >= '2' && letter <= '9' {
			letter = anyDigit
		}

		pattern = append(pattern, letter)
	}

	return pattern
}

func (cache *Cache) shaped(text []rune, style Style) []font.GID {
	cache.ligText = cache.ligText[:0]

	for _, letter := range text {
		cache.ligText = utf8.AppendRune(cache.ligText, letter)
	}

	if gids, ok := cache.ligs[style][string(cache.ligText)]; ok {
		return gids
	}

	gids := cache.shape(text, style)

	if cache.ligs[style] == nil || len(cache.ligs[style]) >= maxLigatures {
		cache.ligs[style] = map[string][]font.GID{}
	}

	cache.ligs[style][string(cache.ligText)] = gids
	return gids
}

func (cache *Cache) shape(text []rune, style Style) []font.GID {
	face := cache.styleFace(style)
	out := cache.shaper.Shape(shaping.Input{
		Text:      text,
		RunEnd:    len(text),
		Direction: di.DirectionLTR,
		Face:      face.Face,
		Size:      fixed.I(int(cache.px)),
		Script:    language.Latin,
		Language:  english,
	})

	if len(out.Glyphs) != len(text) {
		return nil
	}

	gids := make([]font.GID, len(text))
	changed := false

	for _, glyph := range out.Glyphs {
		if glyph.RuneCount != 1 || glyph.GlyphCount != 1 || glyph.ClusterIndex >= len(text) {
			return nil
		}

		nominal, _ := face.NominalGlyph(text[glyph.ClusterIndex])

		if glyph.GlyphID != nominal {
			gids[glyph.ClusterIndex] = glyph.GlyphID
			changed = true
		}
	}

	if !changed {
		return nil
	}

	return gids
}

func (cache *Cache) GetGlyph(gid font.GID, style Style) *Glyph {
	key := gidKey{gid, style}

	cache.mu.Lock()
	glyph, ok := cache.byGID[key]
	cache.mu.Unlock()

	if ok {
		return glyph
	}

	glyph = cache.renderFace(cache.styleFace(style), gid, style, 1)

	cache.mu.Lock()

	if len(cache.byGID) >= maxGlyphs {
		clear(cache.byGID)
	}

	cache.byGID[key] = glyph
	cache.mu.Unlock()
	return glyph
}
