package version

import (
	"runtime"
	"runtime/debug"
)

const (
	Repo    = "https://github.com/northlighthq/windgate"
	Website = "https://northlighthq.github.io/plattyssh.github.io/"
)

var Version = "0.1.0-dev"

func Go() string {
	return runtime.Version()
}

func Commit() string {
	info, ok := debug.ReadBuildInfo()

	if !ok {
		return ""
	}

	for _, buildSetting := range info.Settings {
		if buildSetting.Key == "vcs.revision" && len(buildSetting.Value) >= 7 {
			return buildSetting.Value[:7]
		}
	}

	return ""
}
