package desktop

import (
	"testing"
	"time"
)

func TestHiddenPanesAreToldApartFromShownOnes(t *testing.T) {
	var clock frameClock
	clock.begin(time.Now())
	shownAt := clock.number.Load()

	clock.begin(time.Now())

	if !clock.recentlyShown(shownAt) {
		t.Fatal("got hidden, want shown for a pane drawn in the previous frame")
	}

	clock.begin(time.Now())

	if clock.recentlyShown(shownAt) {
		t.Fatal("got shown, want hidden for a pane missing from the last frame")
	}
}

func TestRedrawLimitJoinsRequestsIntoOne(t *testing.T) {
	var limit redrawLimit
	redraws := make(chan struct{}, 100)
	redraw := func() { redraws <- struct{}{} }

	limit.request(0, redraw)

	if got := len(redraws); got != 1 {
		t.Fatalf("got %d redraws at once, want 1", got)
	}

	<-redraws

	for range 50 {
		limit.request(20*time.Millisecond, redraw)
	}

	<-redraws
	time.Sleep(60 * time.Millisecond)

	if got := len(redraws); got != 0 {
		t.Fatalf("got %d extra redraws, want 0", got)
	}

	limit.request(time.Millisecond, redraw)
	<-redraws
}
