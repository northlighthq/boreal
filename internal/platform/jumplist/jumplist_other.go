//go:build !windows

package jumplist

const Supported = false

func Set(menu Menu) ([]string, error) {
	return nil, nil
}
