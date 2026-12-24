package desktop

import "testing"

func TestLeavingPaneSlidesOutOfItsOwnSide(t *testing.T) {
	cases := []struct {
		name                       string
		first                      bool
		left                       float32
		remaining, paneAt, sibling int
	}{
		{"second starts in place", false, 1, 750, 750, 0},
		{"second ends past the far edge", false, 0, 1000, 1000, 0},
		{"first starts in place", true, 1, 750, 0, 250},
		{"first ends before the near edge", true, 0, 1000, -250, 0},
	}

	for _, tc := range cases {
		leaving := leavingPane{first: tc.first, share: 0.25}
		full, remaining, paneAt, siblingAt := leaving.place(1000, tc.left)

		if full != 250 || remaining != tc.remaining || paneAt != tc.paneAt || siblingAt != tc.sibling {
			t.Errorf("%s: got full %d, remaining %d, pane at %d, sibling at %d", tc.name, full, remaining, paneAt, siblingAt)
		}
	}
}

func TestLeavingPaneKeepsItsShareOfTheSplit(t *testing.T) {
	first, second := &Pane{}, &Pane{}
	split := &node{pane: first}
	split.split(second, true)
	split.ratio = 0.75

	if got := split.leave(split.first, false); !got.first || got.share != 0.75 || got.pane != first {
		t.Errorf("first pane: got first %v, share %v", got.first, got.share)
	}

	if got := split.leave(split.second, false); got.first || got.share != 0.25 || got.pane != second {
		t.Errorf("second pane: got first %v, share %v", got.first, got.share)
	}
}
