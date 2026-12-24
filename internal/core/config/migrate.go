package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	vaultFile   = "vault.dat"
	asideFormat = "20060102-150405"
)

type MigrateError struct {
	From string
	To   string
	Err  error
}

func (failure *MigrateError) Error() string {
	return fmt.Sprintf("config: move %s to %s: %v", failure.From, failure.To, failure.Err)
}

func (failure *MigrateError) Unwrap() error {
	return failure.Err
}

func Migrate() error {
	base, err := os.UserConfigDir()

	if err != nil {
		return err
	}

	dir := filepath.Join(base, appDir)

	for _, legacy := range legacyDirs {
		from := filepath.Join(base, legacy)

		if !exists(from) {
			continue
		}

		return migrateFrom(from, dir)
	}

	return nil
}

func migrateFrom(from, dir string) error {
	aside := ""

	if exists(dir) {
		if exists(filepath.Join(dir, vaultFile)) || !exists(filepath.Join(from, vaultFile)) {
			return nil
		}

		aside = dir + "-" + time.Now().Format(asideFormat)

		if err := os.Rename(dir, aside); err != nil {
			return &MigrateError{From: dir, To: aside, Err: err}
		}
	}

	if err := os.Rename(from, dir); err != nil {
		if aside != "" {
			err = errors.Join(err, os.Rename(aside, dir))
		}

		return &MigrateError{From: from, To: dir, Err: err}
	}

	return nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
