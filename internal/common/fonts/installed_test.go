package fonts

import (
	"testing"

	gotext "github.com/go-text/typesetting/font"
)

func TestStyleSlot(t *testing.T) {
	cases := map[string]struct {
		aspect gotext.Aspect
		want   int
	}{
		"regular":     {gotext.Aspect{Style: gotext.StyleNormal, Weight: gotext.WeightNormal}, regularSlot},
		"medium":      {gotext.Aspect{Style: gotext.StyleNormal, Weight: 500}, regularSlot},
		"bold":        {gotext.Aspect{Style: gotext.StyleNormal, Weight: gotext.WeightBold}, boldSlot},
		"semibold":    {gotext.Aspect{Style: gotext.StyleNormal, Weight: 600}, boldSlot},
		"italic":      {gotext.Aspect{Style: gotext.StyleItalic, Weight: gotext.WeightNormal}, italicSlot},
		"bold italic": {gotext.Aspect{Style: gotext.StyleItalic, Weight: gotext.WeightBold}, boldItalicSlot},
	}

	for name, current := range cases {
		t.Run(name, func(t *testing.T) {
			if got, _ := styleSlot(current.aspect); got != current.want {
				t.Fatalf("got slot %d, want %d", got, current.want)
			}
		})
	}
}

func TestStyleSlotPrefersExactWeight(t *testing.T) {
	_, regular := styleSlot(gotext.Aspect{Weight: gotext.WeightNormal})
	_, medium := styleSlot(gotext.Aspect{Weight: 500})

	if regular >= medium {
		t.Fatalf("got regular score %v, medium %v, want regular closer", regular, medium)
	}
}
