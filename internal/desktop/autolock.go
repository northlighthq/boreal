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

func (a *App) startAutoLock() {
	go func() {
		a.autoLock.helloReady.Store(hello.Available())
		a.Invalidate()
	}()

	go a.watchSession()
}

func (a *App) watchSession() {
	t := time.NewTicker(sessionPollEvery)
	defer t.Stop()

	for range t.C {
		locked := sessionlock.Locked()

		if locked == a.autoLock.sessionLocked.Swap(locked) || !locked {
			continue
		}

		a.autoLock.pending.Store(true)
		a.Invalidate()
	}
}

func (a *App) systemLock() {
	if !a.autoLock.pending.Swap(false) || !a.settings.LockOnSystemLock || !a.CanLock() {
		return
	}

	a.lockInstantly()
}

func (a *App) HelloAvailable() bool {
	return a.autoLock.helloReady.Load()
}

func (a *App) canHello() bool {
	return a.settings.WindowsHello && a.HelloAvailable() && a.vault.OSUnlock()
}

func (a *App) CanLock() bool {
	return a.vault.HasPassword() || a.canHello()
}

func (a *App) unlockWithHello() {
	l := &a.lock

	if l.busy {
		return
	}

	l.busy, l.viaHello, l.err = true, true, ""
	l.result = make(chan error, 1)
	result, hwnd := l.result, a.view

	go func() {
		err := hello.Verify(hwnd, helloMessage)

		if err == nil {
			err = a.vault.UnlockOS()
		}

		result <- err
		a.Invalidate()
	}()
}
