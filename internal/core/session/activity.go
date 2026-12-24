package session

import (
	"sync"
	"time"
)

const (
	startupQuiet = 5 * time.Second
	echoQuiet    = 500 * time.Millisecond
)

type activity struct {
	mu    sync.Mutex
	quiet time.Time
	last  time.Time
}

func (activity *activity) hush(now time.Time, wait time.Duration) {
	activity.mu.Lock()
	defer activity.mu.Unlock()

	if until := now.Add(wait); until.After(activity.quiet) {
		activity.quiet = until
	}
}

func (activity *activity) note(now time.Time) {
	activity.mu.Lock()
	defer activity.mu.Unlock()

	if now.Before(activity.quiet) {
		return
	}

	activity.last = now
}

func (activity *activity) latest() time.Time {
	activity.mu.Lock()
	defer activity.mu.Unlock()
	return activity.last
}

func (session *Session) LastOutput() time.Time {
	return session.activity.latest()
}
