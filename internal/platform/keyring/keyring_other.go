//go:build !linux && !(darwin && cgo)

package keyring

const (
	appService    = "Windgate"
	legacyService = "Boreal"
)

func systemSet(service, id, label string, secret []byte) error {
	return ErrUnsupported
}

func systemGet(service, id string) ([]byte, error) {
	return nil, ErrUnsupported
}

func systemDelete(service, id string) error {
	return ErrUnsupported
}
