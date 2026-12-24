package desktop

import (
	"fmt"
	"image/color"
	"log"
	"os"
	"path/filepath"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/config"
)

const (
	taskbarIconDir = "taskbar-icons"
	brandInset     = 1.0 / 12
)

var (
	taskbarLightGlyph = color.NRGBA{R: 0xf2, G: 0xf2, B: 0xf2, A: 0xff}
	taskbarDarkGlyph  = color.NRGBA{R: 0x1f, G: 0x1f, B: 0x1f, A: 0xff}
)

type taskbarIcons struct {
	light bool
}

func (set taskbarIcons) glyph(name string, icon *icons.Icon) string {
	return set.file(name, icon, color.NRGBA{}, 0)
}

func (set taskbarIcons) brand(name string, icon *icons.Icon, tint color.NRGBA) string {
	return set.file("os-"+name, icon, tint, brandInset)
}

func (set taskbarIcons) file(name string, icon *icons.Icon, tint color.NRGBA, inset float32) string {
	text := taskbarLightGlyph

	if set.light {
		text = taskbarDarkGlyph
	}

	if tint.A == 0 {
		tint = text
	}

	tint = kit.LegibleTint(tint, text, !set.light)
	dir, err := config.Dir()

	if err != nil {
		return ""
	}

	dir = filepath.Join(dir, taskbarIconDir)
	path := filepath.Join(dir, fmt.Sprintf("%s-%02x%02x%02x.ico", name, tint.R, tint.G, tint.B))

	if _, err := os.Stat(path); err == nil {
		return path
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("taskbar: icons: %v", err)
		return ""
	}

	if err := config.WriteAtomic(path, icon.ICO(tint, inset)); err != nil {
		log.Printf("taskbar: icon %s: %v", name, err)
		return ""
	}

	return path
}
