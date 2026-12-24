package settings

import (
	"slices"
	"testing"
)

func TestSelectedFontStaysListedUntilTheScanEnds(t *testing.T) {
	builtIn := []string{"JetBrains Mono", "Fira Code"}

	if got, want := fontChoices(slices.Clone(builtIn), "Consolas", false), append(slices.Clone(builtIn), "Consolas"); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	if got := fontChoices(slices.Clone(builtIn), "Fira Code", false); !slices.Equal(got, builtIn) {
		t.Fatalf("got %v, want %v", got, builtIn)
	}

	if got := fontChoices(slices.Clone(builtIn), "Uninstalled", true); !slices.Equal(got, builtIn) {
		t.Fatalf("got %v, want %v", got, builtIn)
	}
}
