//go:build !windows

package jumplist

const Supported = false

func LightTheme() bool {
	return false
}

func Set(menu Menu) ([]string, error) {
	return nil, nil
}
