package desktop

import (
	"gioui.org/io/system"

	"github.com/northlighthq/windgate/internal/core/launch"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/hosts"
	"github.com/northlighthq/windgate/internal/platform/instance"
)

func (app *App) startLaunches(args []string) {
	if request, ok := launch.Parse(args); ok && !app.alreadyLocked(request) {
		app.launches <- request
	}

	stop, err := instance.Listen(func(args []string) {
		request, ok := launch.Parse(args)

		if !ok {
			return
		}

		if !app.alreadyLocked(request) {
			select {
			case app.launches <- request:
			default:
			}
		}

		app.win.Perform(system.ActionRaise)
		app.Invalidate()
	})

	if err == nil {
		app.stopListen = stop
	}
}

func (app *App) alreadyLocked(request launch.Request) bool {
	return request.Kind == launch.KindLock && app.vault.Locked()
}

func (app *App) handleLaunches() {
	for {
		select {
		case request := <-app.launches:
			app.openLaunch(request)
		default:
			return
		}
	}
}

func (app *App) openLaunch(request launch.Request) {
	switch request.Kind {
	case launch.KindTerminal:
		app.NewLocalTab(app.DefaultProfile())
		return
	case launch.KindNewHost:
		if app.modal == nil {
			app.OpenDocked(base.Right, hosts.NewEditor(app, hosts.Defaults()))
		}

		return
	case launch.KindSearch:
		if app.modal == nil {
			app.palette.Show()
		}

		return
	case launch.KindLock:
		app.LockVault()
		return
	}

	host, ok := app.launchHost(request)

	if !ok {
		app.toasts.Error("Host not found", "It may have been deleted from Windgate.")
		return
	}

	pane := app.newSSHPane(host)
	app.ws.addTab(pane)

	if request.Kind != launch.KindSFTP {
		app.sftpOnConnect(host)
		return
	}

	if request.Dir != "" {
		app.tools.sftp.Want(pane.sess.ID, request.Dir)
	}

	app.tools.show(app, app.tools.sftp)
}

func (app *App) launchHost(request launch.Request) (vault.Host, bool) {
	if request.HostID != "" {
		return app.vault.Host(request.HostID)
	}

	return app.savedHost(request.Host), true
}

func (app *App) savedHost(host vault.Host) vault.Host {
	for _, saved := range app.vault.Snapshot().Hosts {
		if saved.Address == host.Address && (host.Username == "" || saved.Username == host.Username) && (host.Port == 22 || saved.Port == host.Port) {
			return saved
		}
	}

	host.Label = host.Address
	return host
}
