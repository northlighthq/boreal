//go:build !windows && !(linux && !android)

package update

func SelfUpdate() bool { return false }

func assetFor(version string, kind Kind) string { return "" }

func Detect() Kind { return Portable }

func Prepare(path string, kind Kind) error { return ErrMissing }

func Launch(path string, kind Kind) error { return ErrMissing }

func Cleanup(dir string) {}
