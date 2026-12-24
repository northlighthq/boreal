package fonts

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"github.com/northlighthq/glyphs"
)

const (
	Mono font.Typeface = "Geist Mono"
	UI   font.Typeface = "Segoe UI, Geist"
)

//go:embed data/*.ttf
var data embed.FS

var monoFiles = []string{
	"GeistMono-Regular.ttf",
}

var uiFiles = []string{
	"Geist-Regular.ttf",
	"Geist-Medium.ttf",
	"Geist-SemiBold.ttf",
	"Geist-Bold.ttf",
}

func Load() (*text.Shaper, font.Font) {
	faces := embedded(monoFiles)

	faces = append(faces, systemUI()...)
	faces = append(faces, embedded(uiFiles)...)

	return text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces)), font.Font{Typeface: Mono}
}

func LoadEmbedded() (*text.Shaper, font.Font) {
	faces := append(embedded(monoFiles), embedded(uiFiles)...)
	faces = append(faces, embedded([]string{terminalFiles[JetBrainsMono][0], terminalFiles[FiraCode][0]})...)
	return text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces)), font.Font{Typeface: Mono}
}

const (
	JetBrainsMono = "JetBrains Mono"
	FiraCode      = "Fira Code"
	GeistMono     = "Geist Mono"
)

var TerminalFonts = []string{JetBrainsMono, FiraCode, GeistMono}

var terminalFiles = map[string][4]string{
	JetBrainsMono: {"JetBrainsMono-Regular.ttf", "JetBrainsMono-Bold.ttf", "JetBrainsMono-Italic.ttf", "JetBrainsMono-BoldItalic.ttf"},
	FiraCode:      {"FiraCode-Regular.ttf", "FiraCode-Bold.ttf", "FiraCode-Regular.ttf", "FiraCode-Bold.ttf"},
	GeistMono:     {"GeistMono-Regular.ttf", "GeistMono-Bold.ttf", "GeistMono-Italic.ttf", "GeistMono-BoldItalic.ttf"},
}

var (
	glyphMu   sync.Mutex
	glyphSets = map[string]*glyphs.Set{}
)

func TerminalFamily(name string) string {
	if _, ok := terminalFiles[name]; ok {
		return name
	}

	return TerminalFonts[0]
}

func Glyphs(family string) (*glyphs.Set, error) {
	var source fs.FS = data
	var paths [4]string

	if family == "" {
		family = TerminalFonts[0]
	}

	files, ok := terminalFiles[family]

	for slot, file := range files {
		paths[slot] = "data/" + file
	}

	if !ok {
		if installedPaths, found := installedFiles(family); found {
			source, paths = absoluteFS{}, installedPaths
		} else {
			family = TerminalFonts[0]

			for slot, file := range terminalFiles[family] {
				paths[slot] = "data/" + file
			}
		}
	}

	glyphMu.Lock()
	defer glyphMu.Unlock()

	if set := glyphSets[family]; set != nil {
		return set, nil
	}

	set, err := glyphs.NewSet(source, paths)

	if err != nil {
		return nil, err
	}

	glyphSets[family] = set
	return set, nil
}

var systemUIFiles = []string{"segoeui.ttf", "seguisb.ttf"}

func systemUI() []font.FontFace {
	windir := os.Getenv("WINDIR")

	if windir == "" {
		return nil
	}

	dir := filepath.Join(windir, "Fonts")

	var faces []font.FontFace

	for _, name := range systemUIFiles {
		data, err := os.ReadFile(filepath.Join(dir, name))

		if err != nil {
			continue
		}

		fs, err := opentype.ParseCollection(data)

		if err != nil {
			continue
		}

		faces = append(faces, fs...)
	}

	return faces
}

func embedded(names []string) []font.FontFace {
	var faces []font.FontFace

	for _, name := range names {
		raw, err := data.ReadFile("data/" + name)

		if err != nil {
			continue
		}

		fs, err := opentype.ParseCollection(raw)

		if err != nil {
			continue
		}

		faces = append(faces, fs...)
	}

	return faces
}
