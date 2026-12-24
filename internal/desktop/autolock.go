package desktop

import (
	"sync/atomic"
	"time"

	"github.com/northlighthq/windgate/internal/platform/hello"
	"github.com/northlighthq/windgate/internal/platform/sessionlock"
)

const (
	sessionPollEvery = 2 * time.Second
	helloMessage     = "Unlock Windgate"
)

type autoLock struct {
	helloReady    atomic.Bool
	sessionLocked atomic.Bool
	pending       atomic.Bool
}

func (app *App) startAutoLock() {
	go func() {
		app.autoLock.helloReady.Store(hello.Available())
		app.Invalidate()
	}()

	go app.watchSession()
}

func (app *App) watchSession() {
	ticker := time.NewTicker(sessionPollEvery)
	defer ticker.Stop()

	for range ticker.C {
		locked := sessionlock.Locked()

		if locked == app.autoLock.sessionLocked.Swap(locked) || !locked {
			continue
		}

		app.autoLock.pending.Store(true)
		app.Invalidate()
	}
}

func (app *App) systemLock() {
	if !app.autoLock.pending.Swap(false) || !app.settings.LockOnSystemLock || !app.CanLock() {
		return
	}

	app.lockInstantly()
}

func (app *App) HelloAvailable() bool {
	return app.autoLock.helloReady.Load()
}

func (app *App) canHello() bool {
	return app.settings.WindowsHello && app.HelloAvailable() && app.vault.OSUnlock()
}

func (app *App) CanLock() bool {
	return app.vault.HasPassword() || app.canHello()
}

func (app *App) unlockWithHello() {
	lockScreen := &app.lock

	if lockScreen.busy {
		return
	}

	lockScreen.busy, lockScreen.viaHello, lockScreen.err = true, true, ""
	lockScreen.result = make(chan error, 1)
	result, hwnd := lockScreen.result, app.view

	go func() {
		err := hello.Verify(hwnd, helloMessage)

		if err == nil {
			err = app.vault.UnlockOS()
		}

		result <- err
		app.Invalidate()
	}()
}
