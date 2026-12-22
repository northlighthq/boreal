package fonts

import (
	"os"
	"path/filepath"
)

func fontDirs() []string {
	dirs := []string{"/System/Library/Fonts", "/Library/Fonts"}

	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Library", "Fonts"))
	}

	return dirs
}
