package edits

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/pkg/sftp"
)

func Changed(client *sftp.Client, d Draft, local string) (bool, error) {
	info, err := client.Stat(d.Remote)

	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	if d.Base.Same(StampOf(info)) {
		return false, nil
	}

	if !d.Sending {
		return true, nil
	}

	ours, err := unfinished(client, d.Remote, local)
	return !ours, err
}

func unfinished(client *sftp.Client, remote, local string) (bool, error) {
	theirs, err := client.Open(remote)

	if err != nil {
		return false, err
	}

	defer theirs.Close()

	mine, err := os.Open(local)

	if err != nil {
		return false, err
	}

	defer mine.Close()

	there := sha256.New()
	size, err := io.Copy(there, theirs)

	if err != nil {
		return false, err
	}

	here := sha256.New()

	if _, err := io.CopyN(here, mine, size); err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}

	return bytes.Equal(there.Sum(nil), here.Sum(nil)), nil
}
