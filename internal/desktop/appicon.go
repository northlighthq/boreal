package desktop

import (
	"image"
	"log"
	"os"
	"path/filepath"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/mark"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/platform/appicon"
)

var appIconSides = []int{16, 20, 24, 32, 40, 48, 64, 256}

func (app *App) applyAppIcon() {
	view, style := app.view, app.settings.AppIcon

	if view == 0 {
		return
	}

	if style != config.AppIconLight {
		style = config.AppIconDark
	}

	path, err := appIconPath(style)

	if err != nil {
		log.Printf("appicon: %v", err)
		return
	}

	go app.win.Run(func() {
		if err := appicon.Apply(view, path); err != nil {
			log.Printf("appicon: %v", err)
		}
	})
}

func appIconPath(style string) (string, error) {
	dir, err := config.Dir()

	if err != nil {
		return "", err
	}

	path := filepath.Join(dir, taskbarIconDir, "app-icon-"+style+".ico")

	if _, err := os.Stat(path); err == nil {
		return path, nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}

	rasters := make([]*image.NRGBA, len(appIconSides))

	for index, side := range appIconSides {
		rasters[index] = mark.AppIcon(side, style == config.AppIconLight)
	}

	return path, config.WriteAtomic(path, icons.EncodeICO(rasters))
}
