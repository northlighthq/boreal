package icons

import "testing"

func TestEvenOddFlipsAHoleDrawnTheSameWayAsItsOutline(t *testing.T) {
	segs := evenOdd(parsePath("M2 2H22V22H2Z M8 8H16V16H8Z"))
	contours := splitContours(segs)

	if len(contours) != 2 {
		t.Fatalf("got %d contours, want 2", len(contours))
	}

	outer, hole := signedArea(flatten(contours[0])), signedArea(flatten(contours[1]))

	if outer*hole >= 0 {
		t.Errorf("got areas %v and %v, want opposite signs", outer, hole)
	}
}

func TestEveryIconAlternatesWindingWithDepth(t *testing.T) {
	for name, mingcutePath := range mingcutePaths {
		contours := splitContours(evenOdd(parsePath(mingcutePath)))

		for index, contour := range contours {
			polygon := flatten(contour)
			depth := 0

			for next, other := range contours {
				if next != index && inside(polygon[0], flatten(other)) {
					depth++
				}
			}

			if clockwise := signedArea(polygon) > 0; clockwise != (depth%2 == 0) {
				t.Errorf("%s: contour %d has the wrong winding for depth %d", name, index, depth)
			}
		}
	}
}
