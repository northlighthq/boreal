package kit

import (
	"image/color"
	"testing"
)

func TestHSVRoundTrip(t *testing.T) {
	colors := []color.NRGBA{
		{R: 0x00, G: 0x00, B: 0x00, A: 0xff},
		{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
		{R: 0xe5, G: 0x67, B: 0x6b, A: 0xff},
		{R: 0x8f, G: 0xcf, B: 0x8a, A: 0xff},
		{R: 0x7a, G: 0xa7, B: 0xf0, A: 0xff},
		{R: 0xc4, G: 0x9b, B: 0xef, A: 0xff},
		{R: 0x12, G: 0x34, B: 0x56, A: 0xff},
	}

	for _, want := range colors {
		hue, saturation, value := toHSV(want)

		if got := fromHSV(hue, saturation, value); got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestFromHSVPrimaries(t *testing.T) {
	cases := map[float32]color.NRGBA{
		0:   {R: 0xff, A: 0xff},
		120: {G: 0xff, A: 0xff},
		240: {B: 0xff, A: 0xff},
		360: {R: 0xff, A: 0xff},
	}

	for hue, want := range cases {
		if got := fromHSV(hue, 1, 1); got != want {
			t.Fatalf("hue %v: got %v, want %v", hue, got, want)
		}
	}
}
