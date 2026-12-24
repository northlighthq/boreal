package keyring

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/platform/android"
)

const (
	appService    = "Windgate"
	legacyService = "Boreal"

	folder = "keyring"
)

func systemSet(service, id, label string, secret []byte) error {
	path, err := file(service, id)

	if err != nil {
		return err
	}

	sealed, err := android.Seal(secret)

	if err != nil {
		return ErrUnsupported
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	return config.WriteAtomic(path, sealed)
}

func systemGet(service, id string) ([]byte, error) {
	path, err := file(service, id)

	if err != nil {
		return nil, err
	}

	sealed, err := os.ReadFile(path)

	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}

	if err != nil {
		return nil, err
	}

	return android.Open(sealed)
}

func systemDelete(service, id string) error {
	if service != appService {
		return nil
	}

	path, err := file(service, id)

	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

func file(service, id string) (string, error) {
	if service != appService || id == "" || strings.ContainsAny(id, `/\.`) {
		return "", ErrNotFound
	}

	dir, err := config.Dir()

	if err != nil {
		return "", err
	}

	return filepath.Join(dir, folder, id), nil
}
