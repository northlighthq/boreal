package access

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"

	"github.com/pkg/sftp"
)

const (
	sshDir         = ".ssh"
	authorizedName = "authorized_keys"
	backupSuffix   = ".windgate-backup"
	tmpSuffix      = ".windgate-tmp"
	maxFileSize    = 1 << 20
	dirMode        = 0o700
	fileMode       = 0o600
)

var (
	ErrChanged = errors.New("authorized_keys changed on the server while Windgate was editing it; try again")
	ErrLink    = errors.New("authorized_keys is a link on the server, so Windgate won't rewrite it")
	ErrTooBig  = errors.New("authorized_keys is larger than 1 MB, so Windgate won't edit it")
)

type Files interface {
	Read() ([]byte, error)
	Replace(old, next []byte) error
}

type remote struct {
	client *sftp.Client
}

func Remote(client *sftp.Client) Files {
	return remote{client: client}
}

func authorizedPath() string {
	return path.Join(sshDir, authorizedName)
}

func (remote remote) Read() ([]byte, error) {
	location := authorizedPath()
	info, err := remote.client.Lstat(location)

	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	if info.Mode()&fs.ModeSymlink != 0 {
		return nil, ErrLink
	}

	if info.Size() > maxFileSize {
		return nil, ErrTooBig
	}

	file, err := remote.client.Open(location)

	if err != nil {
		return nil, err
	}

	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))

	if err != nil {
		return nil, err
	}

	if len(data) > maxFileSize {
		return nil, ErrTooBig
	}

	return data, nil
}

func (remote remote) Replace(old, next []byte) error {
	current, err := remote.Read()

	if err != nil {
		return err
	}

	if !bytes.Equal(current, old) {
		return ErrChanged
	}

	if err := remote.ensureDir(); err != nil {
		return err
	}

	location := authorizedPath()

	if current != nil {
		if err := remote.write(location+backupSuffix, current); err != nil {
			return fmt.Errorf("backing up authorized_keys: %w", err)
		}
	}

	tmp := location + tmpSuffix

	if err := remote.write(tmp, next); err != nil {
		remote.client.Remove(tmp)
		return err
	}

	if err := remote.client.PosixRename(tmp, location); err != nil {
		remote.client.Remove(tmp)
		return fmt.Errorf("replacing authorized_keys: %w", err)
	}

	return nil
}

func (remote remote) ensureDir() error {
	info, err := remote.client.Lstat(sshDir)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := remote.client.Mkdir(sshDir); err != nil {
			return err
		}

		return remote.client.Chmod(sshDir, dirMode)
	case err != nil:
		return err
	case !info.IsDir():
		return fmt.Errorf("%s on the server isn't a folder", sshDir)
	}

	return nil
}

func (remote remote) write(location string, data []byte) error {
	file, err := remote.client.OpenFile(location, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)

	if err != nil {
		return err
	}

	if err := file.Chmod(fileMode); err != nil {
		file.Close()
		return err
	}

	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}

	return file.Close()
}
