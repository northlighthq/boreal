package termscheme

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const sampleWarpTheme = `name: Ember
accent: '#ff8800'
background: '#101010'
foreground: '#eeeeee'
details: darker
terminal_colors:
  normal:
    black: '#000000'
    red: '#aa0000'
    green: '#00aa00'
    yellow: '#aaaa00'
    blue: '#0000aa'
    magenta: '#aa00aa'
    cyan: '#00aaaa'
    white: '#aaaaaa'
  bright:
    black: '#555'
    red: '#ff5555'
    green: '#55ff55'
    yellow: '#ffff55'
    blue: '#5555ff'
    magenta: '#ff55ff'
    cyan: '#55ffff'
    white: '#ffffff'
`

const sampleWindowsScheme = `{
  "name": "Campbell",
  "background": "#0C0C0C",
  "foreground": "#CCCCCC",
  "cursorColor": "#FFFFFF",
  "selectionBackground": "#264F78",
  "black": "#0C0C0C", "red": "#C50F1F", "green": "#13A10E", "yellow": "#C19C00",
  "blue": "#0037DA", "purple": "#881798", "cyan": "#3A96DD", "white": "#CCCCCC",
  "brightBlack": "#767676", "brightRed": "#E74856", "brightGreen": "#16C60C", "brightYellow": "#F9F1A5",
  "brightBlue": "#3B78FF", "brightPurple": "#B4009E", "brightCyan": "#61D6D6", "brightWhite": "#F2F2F2"
}`

func TestParseWarpTheme(t *testing.T) {
	schemes, err := Parse("ember.yaml", []byte(sampleWarpTheme))

	if err != nil {
		t.Fatal(err)
	}

	got := schemes[0]

	if got.Name != "Ember" || got.Background != 0x101010 || got.Foreground != 0xeeeeee {
		t.Fatalf("got %+v, want Ember with its background and foreground", got)
	}

	if !got.HasCursor || got.Cursor != 0xff8800 {
		t.Fatalf("got cursor %06x, want the accent ff8800", got.Cursor)
	}

	if got.ANSI[1] != 0xaa0000 || got.ANSI[8] != 0x555555 || got.ANSI[15] != 0xffffff {
		t.Fatalf("got ansi %06x %06x %06x, want aa0000 555555 ffffff", got.ANSI[1], got.ANSI[8], got.ANSI[15])
	}
}

func TestParseWindowsTerminalScheme(t *testing.T) {
	schemes, err := Parse("campbell.json", []byte(sampleWindowsScheme))

	if err != nil {
		t.Fatal(err)
	}

	got := schemes[0]

	if got.Name != "Campbell" || got.ANSI[5] != 0x881798 || got.ANSI[13] != 0xb4009e {
		t.Fatalf("got %+v, want Campbell with purple mapped to magenta", got)
	}

	if !got.HasSelect || got.Selection != 0x264f78 {
		t.Fatalf("got selection %06x, want 264f78", got.Selection)
	}
}

func TestParseWindowsTerminalSettings(t *testing.T) {
	settings := `{"profiles": {}, "schemes": [` + sampleWindowsScheme + `, ` + sampleWindowsScheme + `]}`
	schemes, err := Parse("settings.json", []byte(settings))

	if err != nil {
		t.Fatal(err)
	}

	if len(schemes) != 2 {
		t.Fatalf("got %d schemes, want 2", len(schemes))
	}
}

func TestParseUsesFileNameWithoutName(t *testing.T) {
	schemes, err := Parse("night-owl.yml", []byte(sampleWarpTheme[len("name: Ember\n"):]))

	if err != nil {
		t.Fatal(err)
	}

	if schemes[0].Name != "night-owl" {
		t.Fatalf("got name %q, want night-owl", schemes[0].Name)
	}
}

func TestParseRejects(t *testing.T) {
	cases := map[string]struct {
		file string
		data string
		want error
	}{
		"unknown extension": {"theme.txt", sampleWarpTheme, ErrUnknownFormat},
		"missing color":     {"theme.yaml", "background: '#000000'\nforeground: '#ffffff'\n", ErrMissingColor},
		"invalid color":     {"theme.json", `{"background": "red", "foreground": "#fff"}`, ErrInvalidColor},
		"not json":          {"theme.json", `nope`, ErrUnknownFormat},
	}

	for name, current := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(current.file, []byte(current.data)); !errors.Is(err, current.want) {
				t.Fatalf("got %v, want %v", err, current.want)
			}
		})
	}
}

func TestImportAndLoad(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "themes")

	if _, err := Import(folder, "camp:bell.json", []byte(sampleWindowsScheme)); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(folder, "broken.yaml"), []byte("background: nope"), 0o600); err != nil {
		t.Fatal(err)
	}

	schemes, err := Load(folder)

	if err == nil {
		t.Fatalf("got no error, want the broken file reported")
	}

	if len(schemes) != 1 || schemes[0].Name != "Campbell" {
		t.Fatalf("got %+v, want only Campbell", schemes)
	}

	if _, err := os.Stat(filepath.Join(folder, "camp-bell.json")); err != nil {
		t.Fatalf("got %v, want the file saved with a safe name", err)
	}
}

func TestImportGuessesFormatWithoutExtension(t *testing.T) {
	folder := t.TempDir()

	for _, data := range []string{sampleWindowsScheme, sampleWarpTheme} {
		if _, err := Import(folder, "download", []byte(data)); err != nil {
			t.Fatalf("got %v, want the format guessed from the content", err)
		}
	}

	schemes, err := Load(folder)

	if err != nil || len(schemes) != 2 {
		t.Fatalf("got %d schemes, %v, want 2", len(schemes), err)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	folder := t.TempDir()
	original := Scheme{Name: "My Night", Background: 0x101010, Foreground: 0xeeeeee, Cursor: 0xff8800, HasCursor: true, Selection: 0x333333, HasSelect: true}

	for slot := range original.ANSI {
		original.ANSI[slot] = uint32(slot * 0x0f0f0f)
	}

	path, err := Save(folder, original)

	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	parsed, err := Parse(path, data)

	if err != nil {
		t.Fatal(err)
	}

	if parsed[0] != original {
		t.Fatalf("got %+v, want %+v", parsed[0], original)
	}
}

func TestSaveNeedsName(t *testing.T) {
	if _, err := Save(t.TempDir(), Scheme{}); !errors.Is(err, ErrMissingName) {
		t.Fatalf("got %v, want ErrMissingName", err)
	}
}

func TestLoadMissingFolder(t *testing.T) {
	schemes, err := Load(filepath.Join(t.TempDir(), "missing"))

	if err != nil || schemes != nil {
		t.Fatalf("got %v, %v, want nothing", schemes, err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add("theme.yaml", []byte(sampleWarpTheme))
	f.Add("theme.json", []byte(sampleWindowsScheme))
	f.Add("theme.json", []byte(`[{}]`))

	f.Fuzz(func(t *testing.T, file string, data []byte) {
		Parse(file, data)
	})
}
