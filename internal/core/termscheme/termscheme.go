package termscheme

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	yamlExtension     = ".yaml"
	ymlExtension      = ".yml"
	jsonExtension     = ".json"
	schemeFolderPerm  = 0o700
	schemeFilePerm    = 0o600
	ansiNormalOffset  = 0
	ansiBrightOffset  = 8
	shortHexLength    = 3
	fullHexLength     = 6
	colorPrefix       = "#"
	fileNameFallback  = "scheme"
	darkerDetails     = "darker"
	unsafeNameSymbols = `<>:"/\|?*`
)

var (
	ErrUnknownFormat = errors.New("termscheme: the file isn't a Warp theme or a Windows Terminal scheme")
	ErrMissingColor  = errors.New("termscheme: a required color is missing")
	ErrInvalidColor  = errors.New("termscheme: a color isn't in #rrggbb form")
	ErrMissingName   = errors.New("termscheme: the scheme needs a name")

	Extensions = []string{yamlExtension, ymlExtension, jsonExtension}

	ansiNames         = []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}
	windowsANSINames  = []string{"black", "red", "green", "yellow", "blue", "purple", "cyan", "white"}
	windowsBrightName = "bright"
)

type Scheme struct {
	Name       string
	Background uint32
	Foreground uint32
	Cursor     uint32
	Selection  uint32
	HasCursor  bool
	HasSelect  bool
	ANSI       [16]uint32
}

type savedTheme struct {
	Name           string `yaml:"name"`
	Accent         string `yaml:"accent,omitempty"`
	Cursor         string `yaml:"cursor,omitempty"`
	Selection      string `yaml:"selection,omitempty"`
	Background     string `yaml:"background"`
	Foreground     string `yaml:"foreground"`
	Details        string `yaml:"details"`
	TerminalColors struct {
		Normal map[string]string `yaml:"normal"`
		Bright map[string]string `yaml:"bright"`
	} `yaml:"terminal_colors"`
}

type warpTheme struct {
	Name           string `yaml:"name"`
	Background     string `yaml:"background"`
	Foreground     string `yaml:"foreground"`
	Cursor         string `yaml:"cursor"`
	Accent         string `yaml:"accent"`
	Selection      string `yaml:"selection"`
	TerminalColors struct {
		Normal map[string]string `yaml:"normal"`
		Bright map[string]string `yaml:"bright"`
	} `yaml:"terminal_colors"`
}

func Parse(fileName string, data []byte) ([]Scheme, error) {
	fallback := strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))

	switch strings.ToLower(filepath.Ext(fileName)) {
	case yamlExtension, ymlExtension:
		scheme, err := parseWarp(fallback, data)

		if err != nil {
			return nil, err
		}

		return []Scheme{scheme}, nil
	case jsonExtension:
		return parseWindowsTerminal(fallback, data)
	}

	return nil, ErrUnknownFormat
}

func Load(dir string) ([]Scheme, error) {
	entries, err := os.ReadDir(dir)

	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("termscheme: read folder: %w", err)
	}

	var schemes []Scheme
	var failures []error

	for _, entry := range entries {
		if entry.IsDir() || !supported(entry.Name()) {
			continue
		}

		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))

		if err != nil {
			failures = append(failures, fmt.Errorf("termscheme: read %s: %w", entry.Name(), err))
			continue
		}

		parsed, err := Parse(entry.Name(), data)

		if err != nil {
			failures = append(failures, fmt.Errorf("termscheme: %s: %w", entry.Name(), err))
			continue
		}

		schemes = append(schemes, parsed...)
	}

	sort.SliceStable(schemes, func(left, right int) bool {
		return strings.ToLower(schemes[left].Name) < strings.ToLower(schemes[right].Name)
	})

	return schemes, errors.Join(failures...)
}

func Import(dir, name string, data []byte) ([]Scheme, error) {
	if !supported(name) {
		name = fileNameFallback + guessExtension(data)
	}

	schemes, err := Parse(name, data)

	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(dir, schemeFolderPerm); err != nil {
		return nil, fmt.Errorf("termscheme: create folder: %w", err)
	}

	target := filepath.Join(dir, safeFileName(filepath.Base(name)))

	if err := os.WriteFile(target, data, schemeFilePerm); err != nil {
		return nil, fmt.Errorf("termscheme: save file: %w", err)
	}

	return schemes, nil
}

func Save(dir string, scheme Scheme) (string, error) {
	if strings.TrimSpace(scheme.Name) == "" {
		return "", ErrMissingName
	}

	theme := savedTheme{
		Name:       scheme.Name,
		Background: formatColor(scheme.Background),
		Foreground: formatColor(scheme.Foreground),
		Details:    darkerDetails,
	}

	if scheme.HasCursor {
		theme.Accent, theme.Cursor = formatColor(scheme.Cursor), formatColor(scheme.Cursor)
	}

	if scheme.HasSelect {
		theme.Selection = formatColor(scheme.Selection)
	}

	theme.TerminalColors.Normal = map[string]string{}
	theme.TerminalColors.Bright = map[string]string{}

	for index, name := range ansiNames {
		theme.TerminalColors.Normal[name] = formatColor(scheme.ANSI[ansiNormalOffset+index])
		theme.TerminalColors.Bright[name] = formatColor(scheme.ANSI[ansiBrightOffset+index])
	}

	data, err := yaml.Marshal(theme)

	if err != nil {
		return "", fmt.Errorf("termscheme: encode: %w", err)
	}

	if err := os.MkdirAll(dir, schemeFolderPerm); err != nil {
		return "", fmt.Errorf("termscheme: create folder: %w", err)
	}

	target := filepath.Join(dir, safeFileName(scheme.Name)+yamlExtension)

	if err := os.WriteFile(target, data, schemeFilePerm); err != nil {
		return "", fmt.Errorf("termscheme: save file: %w", err)
	}

	return target, nil
}

func formatColor(value uint32) string {
	return fmt.Sprintf("%s%06x", colorPrefix, value&0xffffff)
}

func guessExtension(data []byte) string {
	trimmed := strings.TrimSpace(string(data))

	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		return jsonExtension
	}

	return yamlExtension
}

func supported(name string) bool {
	extension := strings.ToLower(filepath.Ext(name))

	for _, known := range Extensions {
		if extension == known {
			return true
		}
	}

	return false
}

func safeFileName(name string) string {
	cleaned := strings.Map(func(symbol rune) rune {
		if strings.ContainsRune(unsafeNameSymbols, symbol) || symbol < ' ' {
			return '-'
		}

		return symbol
	}, name)

	if strings.Trim(cleaned, ".-") == "" {
		return fileNameFallback + filepath.Ext(name)
	}

	return cleaned
}

func parseWarp(fallback string, data []byte) (Scheme, error) {
	var theme warpTheme

	if err := yaml.Unmarshal(data, &theme); err != nil {
		return Scheme{}, ErrUnknownFormat
	}

	scheme := Scheme{Name: firstNonEmpty(theme.Name, fallback)}
	var err error

	if scheme.Background, err = requiredColor(theme.Background); err != nil {
		return Scheme{}, err
	}

	if scheme.Foreground, err = requiredColor(theme.Foreground); err != nil {
		return Scheme{}, err
	}

	if cursor := firstNonEmpty(theme.Cursor, theme.Accent); cursor != "" {
		if scheme.Cursor, err = parseColor(cursor); err != nil {
			return Scheme{}, err
		}

		scheme.HasCursor = true
	}

	if theme.Selection != "" {
		if scheme.Selection, err = parseColor(theme.Selection); err != nil {
			return Scheme{}, err
		}

		scheme.HasSelect = true
	}

	if err := fillANSI(&scheme, ansiNormalOffset, ansiNames, theme.TerminalColors.Normal); err != nil {
		return Scheme{}, err
	}

	if err := fillANSI(&scheme, ansiBrightOffset, ansiNames, theme.TerminalColors.Bright); err != nil {
		return Scheme{}, err
	}

	return scheme, nil
}

func parseWindowsTerminal(fallback string, data []byte) ([]Scheme, error) {
	var settings struct {
		Schemes []map[string]any `json:"schemes"`
	}

	if json.Unmarshal(data, &settings) == nil && len(settings.Schemes) > 0 {
		return windowsSchemes(fallback, settings.Schemes)
	}

	var list []map[string]any

	if json.Unmarshal(data, &list) == nil && len(list) > 0 {
		return windowsSchemes(fallback, list)
	}

	var single map[string]any

	if err := json.Unmarshal(data, &single); err != nil || len(single) == 0 {
		return nil, ErrUnknownFormat
	}

	return windowsSchemes(fallback, []map[string]any{single})
}

func windowsSchemes(fallback string, raw []map[string]any) ([]Scheme, error) {
	schemes := make([]Scheme, 0, len(raw))

	for _, values := range raw {
		scheme, err := windowsScheme(fallback, values)

		if err != nil {
			return nil, err
		}

		schemes = append(schemes, scheme)
	}

	return schemes, nil
}

func windowsScheme(fallback string, values map[string]any) (Scheme, error) {
	text := func(key string) string {
		value, _ := values[key].(string)
		return value
	}

	scheme := Scheme{Name: firstNonEmpty(text("name"), fallback)}
	var err error

	if scheme.Background, err = requiredColor(text("background")); err != nil {
		return Scheme{}, err
	}

	if scheme.Foreground, err = requiredColor(text("foreground")); err != nil {
		return Scheme{}, err
	}

	if cursor := text("cursorColor"); cursor != "" {
		if scheme.Cursor, err = parseColor(cursor); err != nil {
			return Scheme{}, err
		}

		scheme.HasCursor = true
	}

	if selection := text("selectionBackground"); selection != "" {
		if scheme.Selection, err = parseColor(selection); err != nil {
			return Scheme{}, err
		}

		scheme.HasSelect = true
	}

	normal, bright := map[string]string{}, map[string]string{}

	for index, name := range windowsANSINames {
		normal[ansiNames[index]] = text(name)
		bright[ansiNames[index]] = text(windowsBrightName + strings.ToUpper(name[:1]) + name[1:])
	}

	if err := fillANSI(&scheme, ansiNormalOffset, ansiNames, normal); err != nil {
		return Scheme{}, err
	}

	if err := fillANSI(&scheme, ansiBrightOffset, ansiNames, bright); err != nil {
		return Scheme{}, err
	}

	return scheme, nil
}

func fillANSI(scheme *Scheme, offset int, names []string, colors map[string]string) error {
	for index, name := range names {
		value, err := requiredColor(colors[name])

		if err != nil {
			return fmt.Errorf("%w: %s", err, name)
		}

		scheme.ANSI[offset+index] = value
	}

	return nil
}

func requiredColor(value string) (uint32, error) {
	if strings.TrimSpace(value) == "" {
		return 0, ErrMissingColor
	}

	return parseColor(value)
}

func parseColor(value string) (uint32, error) {
	digits := strings.TrimPrefix(strings.TrimSpace(value), colorPrefix)

	if len(digits) == shortHexLength {
		digits = string([]byte{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]})
	}

	if len(digits) != fullHexLength {
		return 0, ErrInvalidColor
	}

	parsed, err := strconv.ParseUint(digits, 16, 32)

	if err != nil {
		return 0, ErrInvalidColor
	}

	return uint32(parsed), nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}

	return ""
}
