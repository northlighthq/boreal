package desktop

import (
	"gioui.org/io/system"

	"github.com/northlighthq/windgate/internal/core/launch"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/hosts"
	"github.com/northlighthq/windgate/internal/platform/instance"
)

func (a *App) startLaunches(args []string) {
	if r, ok := launch.Parse(args); ok && !a.alreadyLocked(r) {
		a.launches <- r
	}

	stop, err := instance.Listen(func(args []string) {
		r, ok := launch.Parse(args)

		if !ok {
			return
		}

		if !a.alreadyLocked(r) {
			select {
			case a.launches <- r:
			default:
			}
		}

		a.win.Perform(system.ActionRaise)
		a.Invalidate()
	})

	if err == nil {
		a.stopListen = stop
	}
}

func (a *App) alreadyLocked(r launch.Request) bool {
	return r.Kind == launch.KindLock && a.vault.Locked()
}

func (a *App) handleLaunches() {
	for {
		select {
		case r := <-a.launches:
			a.openLaunch(r)
		default:
			return
		}
	}
}

func (a *App) openLaunch(r launch.Request) {
	switch r.Kind {
	case launch.KindTerminal:
		a.NewLocalTab(a.DefaultProfile())
		return
	case launch.KindNewHost:
		if a.modal == nil {
			a.OpenDocked(base.Right, hosts.NewEditor(a, hosts.Defaults()))
		}

		return
	case launch.KindSearch:
		if a.modal == nil {
			a.palette.Show()
		}

		return
	case launch.KindLock:
		a.LockVault()
		return
	}

	h, ok := a.launchHost(r)

	if !ok {
		a.toasts.Error("Host not found", "It may have been deleted from Windgate.")
		return
	}

	p := a.newSSHPane(h)
	a.ws.addTab(p)

	if r.Kind != launch.KindSFTP {
		a.sftpOnConnect(h)
		return
	}

	if r.Dir != "" {
		a.tools.sftp.Want(p.sess.ID, r.Dir)
	}

	a.tools.show(a, a.tools.sftp)
}

func (a *App) launchHost(r launch.Request) (vault.Host, bool) {
	if r.HostID != "" {
		return a.vault.Host(r.HostID)
	}

	return a.savedHost(r.Host), true
}

func (a *App) savedHost(h vault.Host) vault.Host {
	for _, saved := range a.vault.Snapshot().Hosts {
		if saved.Address == h.Address && (h.Username == "" || saved.Username == h.Username) && (h.Port == 22 || saved.Port == h.Port) {
			return saved
		}
	}

	h.Label = h.Address
	return h
}
