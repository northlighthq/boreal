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

func Changed(client *sftp.Client, draft Draft, local string) (bool, error) {
	info, err := client.Stat(draft.Remote)

	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	if draft.Base.Same(StampOf(info)) {
		return false, nil
	}

	if !draft.Sending {
		return true, nil
	}

	ours, err := unfinished(client, draft.Remote, local)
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
