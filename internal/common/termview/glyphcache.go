package termview

import (
	"sync"

	"github.com/northlighthq/glyphs"
)

type cacheKey struct {
	fonts *glyphs.Set
	px    int
	line  float32
}

var caches = struct {
	sync.Mutex
	m map[cacheKey]*glyphs.Cache
}{m: map[cacheKey]*glyphs.Cache{}}

func sharedCache(fonts *glyphs.Set, px int, line float32) *glyphs.Cache {
	key := cacheKey{fonts, px, line}

	caches.Lock()
	defer caches.Unlock()

	cache, ok := caches.m[key]

	if !ok {
		for old := range caches.m {
			if old.fonts != fonts {
				delete(caches.m, old)
			}
		}

		cache = glyphs.NewCache(fonts, float32(px), line)
		caches.m[key] = cache
	}

	return cache
}
