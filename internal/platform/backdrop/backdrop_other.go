//go:build !windows

package backdrop

func Supported() bool {
	return false
}

func Apply(window uintptr, kind string) error {
	return ErrUnsupported
}
