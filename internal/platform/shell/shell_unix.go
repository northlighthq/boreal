//go:build !windows && !android

package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
)

var known = []Profile{
	{ID: "bash", Name: "Bash", Command: []string{"bash", "-l"}},
	{ID: "zsh", Name: "Zsh", Command: []string{"zsh", "-l"}},
	{ID: "fish", Name: "Fish", Command: []string{"fish", "-l"}},
}

func Detect() []Profile {
	var out []Profile

	for _, profile := range known {
		if path, err := exec.LookPath(profile.Command[0]); err == nil {
			out = append(out, Profile{ID: profile.ID, Name: profile.Name, Command: []string{path, "-l"}})
		}
	}

	login := filepath.Base(os.Getenv("SHELL"))

	if index := slices.IndexFunc(out, func(profile Profile) bool { return profile.ID == login }); index > 0 {
		profile := out[index]
		out = append([]Profile{profile}, slices.Delete(out, index, index+1)...)
	}

	if len(out) == 0 {
		out = append(out, Profile{ID: "sh", Name: "Shell", Command: []string{"/bin/sh", "-l"}})
	}

	return out
}
