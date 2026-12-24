package base

import (
	"image/color"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/core/config"
)

func HostIcon(s config.Settings, osName string) (*icons.Icon, color.NRGBA) {
	if s.HostIcons == config.HostIconsTerminal {
		return icons.Terminal, color.NRGBA{}
	}

	b, ok := icons.OS(osName)

	if !ok {
		return icons.Terminal, color.NRGBA{}
	}

	if s.HostIconTint == config.HostIconTintMono {
		return b.Icon, color.NRGBA{}
	}

	return b.Icon, b.Color
}
