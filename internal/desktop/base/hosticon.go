package base

import (
	"image/color"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/core/config"
)

func HostIcon(settings config.Settings, osName string) (*icons.Icon, color.NRGBA) {
	if settings.HostIcons == config.HostIconsTerminal {
		return icons.Terminal, color.NRGBA{}
	}

	brand, ok := icons.OS(osName)

	if !ok {
		return icons.Terminal, color.NRGBA{}
	}

	if settings.HostIconTint == config.HostIconTintMono {
		return brand.Icon, color.NRGBA{}
	}

	return brand.Icon, brand.Color
}
