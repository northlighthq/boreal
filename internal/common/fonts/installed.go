package fonts

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	gotext "github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
)

const (
	regularSlot    = 0
	boldSlot       = 1
	italicSlot     = 2
	boldItalicSlot = 3
	boldWeight     = 600
	normalWeight   = 400
)

const latinSample = "aAzZ09"

var fontExtensions = map[string]struct{}{".ttf": {}, ".otf": {}}

type installedFamily struct {
	files  [4]string
	scores [4]float32
	found  [4]bool
}

type absoluteFS struct{}

func (absoluteFS) Open(name string) (fs.File, error) {
	return os.Open(name)
}

var (
	scanOnce      sync.Once
	scanned       atomic.Bool
	installed     map[string]installedFamily
	installedList []string
)

func ScanInstalled() {
	scanOnce.Do(func() {
		installed = map[string]installedFamily{}

		for _, dir := range fontDirs() {
			filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return nil
				}

				if _, ok := fontExtensions[strings.ToLower(filepath.Ext(path))]; ok {
					addInstalled(path)
				}

				return nil
			})
		}

		for name, family := range installed {
			if !family.found[regularSlot] || isEmbedded(name) {
				delete(installed, name)
				continue
			}

			installedList = append(installedList, name)
		}

		sort.Slice(installedList, func(left, right int) bool {
			return strings.ToLower(installedList[left]) < strings.ToLower(installedList[right])
		})
		scanned.Store(true)
	})
}

func Scanned() bool {
	return scanned.Load()
}

func TerminalFamilies() []string {
	families := append([]string{}, TerminalFonts...)

	if scanned.Load() {
		families = append(families, installedList...)
	}

	return families
}

func addInstalled(path string) {
	file, err := os.Open(path)

	if err != nil {
		return
	}

	defer file.Close()

	loader, err := opentype.NewLoader(file)

	if err != nil || !maybeMonospace(loader) {
		return
	}

	face, err := gotext.ParseTTF(file)

	if err != nil || !face.Font.IsMonospace() || !hasLatin(face.Font) {
		return
	}

	description := face.Font.Describe()
	name := strings.TrimSpace(description.Family)

	if name == "" {
		return
	}

	slot, score := styleSlot(description.Aspect)
	family := installed[name]

	if family.found[slot] && family.scores[slot] <= score {
		return
	}

	family.files[slot], family.scores[slot], family.found[slot] = path, score, true
	installed[name] = family
}

func hasLatin(font *gotext.Font) bool {
	for _, letter := range latinSample {
		if _, ok := font.NominalGlyph(letter); !ok {
			return false
		}
	}

	return true
}

func styleSlot(aspect gotext.Aspect) (int, float32) {
	italic := aspect.Style == gotext.StyleItalic
	weight := float32(aspect.Weight)
	bold := weight >= boldWeight
	target := float32(normalWeight)

	if bold {
		target = 700
	}

	distance := weight - target

	if distance < 0 {
		distance = -distance
	}

	switch {
	case bold && italic:
		return boldItalicSlot, distance
	case bold:
		return boldSlot, distance
	case italic:
		return italicSlot, distance
	}

	return regularSlot, distance
}

func installedFiles(name string) ([4]string, bool) {
	ScanInstalled()
	family, ok := installed[name]

	if !ok {
		return [4]string{}, false
	}

	files := family.files

	for slot := range files {
		if family.found[slot] {
			continue
		}

		files[slot] = files[regularSlot]

		if slot == boldItalicSlot && family.found[boldSlot] {
			files[slot] = files[boldSlot]
		}
	}

	return files, true
}

func isEmbedded(name string) bool {
	for _, embedded := range TerminalFonts {
		if strings.EqualFold(embedded, name) {
			return true
		}
	}

	return false
}
