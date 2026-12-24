package transfer

import (
	"path/filepath"
	"strings"
)

var reservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

func SafeName(name string) string {
	name = strings.Map(func(letter rune) rune {
		if letter < 0x20 || strings.ContainsRune(`<>:"/\|?*`, letter) {
			return '_'
		}

		return letter
	}, name)
	name = strings.TrimRight(name, ". ")

	if name == "" {
		return "_"
	}

	if base, _, _ := strings.Cut(name, "."); reservedNames[strings.ToUpper(strings.TrimSpace(base))] {
		name = "_" + name
	}

	return name
}

func localPath(root, remoteRoot, remote string) (string, bool) {
	rest, ok := strings.CutPrefix(remote, remoteRoot)

	if !ok {
		return "", false
	}

	parts := []string{root}

	for _, path := range strings.Split(rest, "/") {
		if path != "" {
			parts = append(parts, SafeName(path))
		}
	}

	return filepath.Join(parts...), true
}
