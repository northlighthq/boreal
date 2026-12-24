package desktop

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gioui.org/io/system"

	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/update"
	"github.com/northlighthq/windgate/internal/core/version"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	updateDelay  = 20 * time.Second
	updateEvery  = 24 * time.Hour
	cacheFolder  = "Windgate"
	updateFolder = "update"
)

type updater struct {
	mu    sync.Mutex
	info  base.UpdateInfo
	rel   update.Release
	path  string
	kind  update.Kind
	busy  bool
	shown float32
}

func updateDir() string {
	cache, err := os.UserCacheDir()

	if err != nil {
		dir, _ := config.Dir()
		return filepath.Join(dir, updateFolder)
	}

	return filepath.Join(cache, cacheFolder, updateFolder)
}

func (app *App) startUpdates() {
	update.Cleanup(updateDir())

	if update.Dev(version.Version) {
		return
	}

	go func() {
		time.Sleep(updateDelay)

		for {
			if app.autoUpdate.Load() {
				app.checkUpdates(false)
			}

			time.Sleep(updateEvery)
		}
	}()
}

func (app *App) Update() base.UpdateInfo {
	updater := &app.updates
	updater.mu.Lock()
	defer updater.mu.Unlock()

	return updater.info
}

func (app *App) CheckForUpdates() {
	go app.checkUpdates(true)
}

func (app *App) checkUpdates(manual bool) {
	updater := &app.updates
	updater.mu.Lock()

	if updater.busy || updater.info.State >= base.UpdateDownloading && updater.info.State != base.UpdateFailed {
		updater.mu.Unlock()
		return
	}

	prev := updater.info
	updater.busy = true
	updater.info.State = base.UpdateChecking
	updater.mu.Unlock()
	app.Invalidate()

	rel, newer, err := update.Check(context.Background(), version.Version)

	updater.mu.Lock()
	updater.busy = false

	switch {
	case err != nil && manual:
		updater.info = base.UpdateInfo{State: base.UpdateFailed, Err: "Couldn't reach GitHub."}
	case err != nil:
		updater.info = prev
	case newer:
		updater.rel = rel
		updater.info = base.UpdateInfo{State: base.UpdateAvailable, Version: rel.Version}
	default:
		updater.info = base.UpdateInfo{State: base.UpdateCurrent}
	}

	info := updater.info
	updater.mu.Unlock()
	app.Invalidate()

	switch {
	case info.State == base.UpdateAvailable && prev.Version != info.Version:
		app.toasts.Info("Windgate "+info.Version+" is available", "Download it from the sidebar or Settings › About.")
	case info.State == base.UpdateCurrent && manual:
		app.toasts.Success("Windgate is up to date", "You have version "+version.Version+".")
	}
}

func (app *App) DownloadUpdate() {
	updater := &app.updates
	updater.mu.Lock()

	if updater.rel.Version == "" || (updater.info.State != base.UpdateAvailable && updater.info.State != base.UpdateFailed) {
		updater.mu.Unlock()
		return
	}

	rel := updater.rel

	if !update.SelfUpdate() {
		updater.mu.Unlock()
		app.OpenURL(rel.Page)
		return
	}

	updater.info = base.UpdateInfo{State: base.UpdateDownloading, Version: rel.Version}
	updater.shown = 0
	updater.mu.Unlock()
	app.Invalidate()

	go func() {
		kind := update.Detect()
		path, err := rel.Download(context.Background(), kind, updateDir(), func(done, total int64) {
			if total <= 0 {
				return
			}

			progress := float32(done) / float32(total)
			updater.mu.Lock()
			updater.info.Progress = progress
			redraw := progress-updater.shown >= 0.01 || progress >= 1

			if redraw {
				updater.shown = progress
			}

			updater.mu.Unlock()

			if redraw {
				app.Invalidate()
			}
		})

		if err == nil {
			err = update.Prepare(path, kind)
		}

		updater.mu.Lock()

		if err != nil {
			updater.info = base.UpdateInfo{State: base.UpdateFailed, Version: rel.Version, Err: err.Error()}
		} else {
			updater.path, updater.kind = path, kind
			updater.info = base.UpdateInfo{State: base.UpdateReady, Version: rel.Version, Progress: 1}
		}

		updater.mu.Unlock()
		app.Invalidate()

		if err != nil {
			app.toasts.Error("Couldn't download the update", err.Error())
			return
		}

		app.toasts.Success("Update ready", "Windgate "+rel.Version+" installs when you restart or close Windgate.")
	}()
}

func (app *App) RestartToUpdate() {
	if app.Update().State == base.UpdateReady {
		app.win.Perform(system.ActionClose)
	}
}

func (app *App) applyUpdate() {
	updater := &app.updates
	updater.mu.Lock()
	defer updater.mu.Unlock()

	if updater.info.State != base.UpdateReady {
		return
	}

	update.Launch(updater.path, updater.kind)
}
