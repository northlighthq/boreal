//go:build !windows

package appicon

func Apply(window uintptr, path string) error {
	return nil
}
