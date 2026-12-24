package desktop

import (
	"context"
	"errors"
	"strings"
	"time"

	"gioui.org/x/explorer"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/toast"
	"github.com/northlighthq/windgate/internal/core/accountsync"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/transfer"
	"github.com/northlighthq/windgate/internal/core/tunnel"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/dragdrop"
	"github.com/northlighthq/windgate/internal/platform/shell"
)

const dragOutFailed = "Windgate couldn't download it from the server. Check the connection and try again."

var _ base.Host = (*App)(nil)

func (app *App) Kit() *kit.Kit                  { return app.kit }
func (app *App) Vault() *vault.Vault            { return app.vault }
func (app *App) Toasts() *toast.Stack           { return &app.toasts }
func (app *App) Explorer() *explorer.Explorer   { return app.explorer }
func (app *App) CloudSync() *accountsync.Syncer { return app.cloud }
func (app *App) Tunnels() *tunnel.Manager       { return app.tunnels }
func (app *App) Settings() config.Settings      { return app.settings }
func (app *App) Profiles() []shell.Profile      { return app.profiles }
func (app *App) CloseDocked(side base.Side)     { app.undock(side) }
func (app *App) ShowTool(tool base.Tool)        { app.tools.show(app, tool) }
func (app *App) ShowPalette()                   { app.palette.Show() }

func (app *App) ActiveSession() *session.Session {
	pane := app.ws.activePane()

	if pane == nil {
		return nil
	}

	return pane.sess
}

func (app *App) UpdateSettings(settings config.Settings) {
	preferences := app.settings
	themeChanged := settings.Theme != preferences.Theme || settings.Accent != preferences.Accent || settings.Density != preferences.Density || settings.Corners != preferences.Corners || settings.TermScheme != preferences.TermScheme
	themeChanged = themeChanged || settings.Backdrop != preferences.Backdrop || settings.FrameOpacity != preferences.FrameOpacity || settings.TermOpacity != preferences.TermOpacity || settings.TermImage != preferences.TermImage || settings.TermImageDim != preferences.TermImageDim || settings.TermImageOpacity != preferences.TermImageOpacity
	app.settings = settings
	app.syncLive()

	if settings.Backdrop != preferences.Backdrop {
		app.applyBackdrop()
	}

	if settings.AppIcon != preferences.AppIcon {
		app.applyAppIcon()
	}

	if themeChanged {
		app.SetTheme(settings.Theme)
	}

	app.applySettings()
}

func (app *App) ConnectSplit(host vault.Host) {
	if tab := app.ws.current(); tab != nil && tab.active != nil {
		app.splitWith(app.newSSHPane(host), true)
		app.sftpOnConnect(host)
		return
	}

	app.Connect(host)
}

func (app *App) OpenSFTP(host vault.Host) {
	app.Connect(host)
	app.tools.show(app, app.tools.sftp)
}

func (app *App) QuickConnect(text string) bool {
	host, ok := sshx.ParseQuickConnect(text)

	if !ok {
		return false
	}

	app.Connect(app.savedHost(host))
	return true
}

func (app *App) splitWith(pane *Pane, vertical bool) {
	tab := app.ws.current()
	cur := tab.active
	leaf, _ := tab.root.find(cur, nil)
	leaf.split(pane, vertical)
	tab.active = pane
	app.ws.show(app.ws.active)
}

var errRuleWithoutHost = errors.New("this rule's host no longer exists")

func (app *App) newTunnels() *tunnel.Manager {
	manager := tunnel.New(func(ctx context.Context, forward vault.Forward) (*sshx.Client, error) {
		host, ok := app.vault.Host(forward.HostID)

		if !ok {
			return nil, errRuleWithoutHost
		}

		keepAlive := time.Duration(app.keepAlive.Load()) * time.Second
		return sshx.Dial(ctx, app.target(host, 0), app.vault, app.hooks(), keepAlive)
	})
	manager.OnChange(app.Invalidate)
	manager.OnNotify(app.toasts.Info, app.toasts.Success, app.toasts.Error)
	return manager
}

func (app *App) dropFiles(paths []string) {
	select {
	case app.drops <- paths:
		app.Invalidate()
	default:
	}
}

func (app *App) handleDrop(paths []string) {
	pane := app.ws.activePane()

	if pane == nil {
		app.toasts.Info("Open a session", "Drop files on an SSH session to upload them via SFTP.")
		return
	}

	if pane.sess.Kind != session.SSH {
		quoted := make([]string, len(paths))

		for index, path := range paths {
			quoted[index] = `"` + path + `"`
		}

		pane.view.SendText(strings.Join(quoted, " "))
		app.Invalidate()
		return
	}

	app.tools.show(app, app.tools.sftp)
	go app.tools.sftp.UploadDropped(pane.sess.ID, paths)
}

func (app *App) Transfers() *transfer.Queue { return app.transfers }

func (app *App) DragOut(files []dragdrop.VirtualFile) {
	dragdrop.OnFailure(func(err error) {
		app.toasts.Error("Couldn't drag the file out", dragOutFailed)
	})

	app.win.Run(func() {
		err := dragdrop.DragVirtual(files)

		switch {
		case errors.Is(err, dragdrop.ErrReleased):
			app.toasts.Info("Keep holding the mouse button", "Windgate was still listing the folder. Drag it again and hold until it moves.")
		case err != nil:
			app.toasts.Error("Couldn't drag the file out", err.Error())
		}
	})
}

func (app *App) OpenURL(link string) { openURL(link) }

func (app *App) syncLive() {
	app.hideAddrs.Store(app.settings.HideAddresses)
	app.keepAlive.Store(int64(app.settings.KeepAlive))
	app.autoUpdate.Store(app.settings.AutoUpdate)
}
