package desktop

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/northlighthq/tlpconv"

	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	bitviseFolder    = "Bitvise"
	bitviseExtension = ".tlp"
	bitviseLabel     = "profile"
	socksBindAddress = "127.0.0.1"
	defaultSSHPort   = 22
)

func (app *App) ImportBitvise() { go app.importBitvise() }

func (app *App) importBitvise() {
	files, err := app.Explorer().ChooseFiles(bitviseExtension)

	if err != nil || len(files) == 0 {
		return
	}

	existing := map[string]struct{}{}

	for _, host := range app.vault.Snapshot().Hosts {
		existing[host.Label] = struct{}{}
	}

	added, failed := 0, []string{}

	for _, file := range files {
		label, imported, ok := app.importBitviseFile(file, existing)
		file.Close()

		if !ok {
			failed = append(failed, label)
			continue
		}

		if imported {
			added++
		}
	}

	message := fmt.Sprintf("%d hosts imported from Bitvise.", added)

	if len(failed) > 0 {
		message += " Couldn't read: " + strings.Join(failed, ", ") + "."
	}

	app.toasts.Success("Import complete", message)
}

func (app *App) importBitviseFile(file io.ReadCloser, existing map[string]struct{}) (string, bool, bool) {
	label := bitviseLabel

	if named, ok := file.(*os.File); ok {
		label = strings.TrimSuffix(filepath.Base(named.Name()), bitviseExtension)
	}

	profile, err := tlpconv.Parse(file)

	if err != nil || profile.Host == "" {
		return label, false, false
	}

	if _, ok := existing[label]; ok {
		return label, false, true
	}

	port := profile.Port

	if port == 0 {
		port = defaultSSHPort
	}

	saved, err := app.vault.SaveHost(vault.Host{
		Label:    label,
		Address:  profile.Host,
		Port:     port,
		Username: profile.User,
		Auth:     vault.AuthAgent,
		Group:    bitviseFolder,
	})

	if err != nil {
		return label, false, false
	}
	existing[label] = struct{}{}

	for _, forward := range bitviseForwards(profile, saved.ID) {
		app.vault.SaveForward(forward)
	}

	return label, true, true
}

func bitviseForwards(profile tlpconv.Profile, hostID string) []vault.Forward {
	forwards := make([]vault.Forward, 0, len(profile.Tunnels)+1)

	for _, tunnel := range profile.Tunnels {
		kind := vault.ForwardLocal

		if tunnel.Direction == tlpconv.DirectionRemote {
			kind = vault.ForwardRemote
		}

		forwards = append(forwards, vault.Forward{
			Label:    fmt.Sprintf("%d → %s:%d", tunnel.ListenPort, tunnel.TargetHost, tunnel.TargetPort),
			HostID:   hostID,
			Kind:     kind,
			BindAddr: tunnel.ListenHost,
			BindPort: tunnel.ListenPort,
			DestHost: tunnel.TargetHost,
			DestPort: tunnel.TargetPort,
		})
	}

	if profile.SocksPort != 0 {
		forwards = append(forwards, vault.Forward{
			Label:    fmt.Sprintf("SOCKS %d", profile.SocksPort),
			HostID:   hostID,
			Kind:     vault.ForwardDynamic,
			BindAddr: socksBindAddress,
			BindPort: profile.SocksPort,
		})
	}

	return forwards
}
