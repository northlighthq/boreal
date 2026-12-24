package hosts

import "github.com/northlighthq/windgate/internal/core/vault"

func (panel *Panel) Collapsed(folder string) bool {
	return panel.collapsed[folder]
}

func (panel *Panel) EditingFolder() bool {
	return panel.edit.active
}

func (panel *Panel) Hosts() []vault.Host {
	return panel.hosts
}

func (panel *Panel) ItemCount() int {
	return len(panel.items())
}

func (panel *Panel) MoreMenuOpen() bool {
	return panel.moreMenu.IsOpen()
}
