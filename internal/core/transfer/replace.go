package transfer

import (
	"errors"
	"io"
	"os"
	"path"

	"github.com/pkg/sftp"
)

const (
	posixRename = "posix-rename@openssh.com"
	unreadable  = 0o200
	maxLinks    = 10
	maxName     = 255
)

var errInPlace = errors.New("the file has to be written in place")

func (job *Job) replaceFile(in *os.File, dst string) error {
	target, info, ok := replaceable(job.client, dst)

	if !ok {
		return errInPlace
	}

	if err := writable(job.client, target); err != nil {
		return err
	}

	part := path.Join(path.Dir(target), "."+path.Base(target)+PartSuffix)
	out, err := createPart(job.client, part, info)

	if err != nil {
		return err
	}

	before := job.done.Load()
	err = job.copy(out, in)

	if cerr := out.Close(); err == nil {
		err = cerr
	}

	if err == nil {
		err = job.ctx.Err()
	}

	if err != nil {
		job.client.Remove(part)
		return err
	}

	err = job.client.Chmod(part, info.Mode())

	if err == nil {
		err = job.client.PosixRename(part, target)
	}

	if err != nil {
		job.client.Remove(part)
		job.done.Store(before)
		return errInPlace
	}

	return nil
}

func replaceable(client *sftp.Client, dst string) (string, os.FileInfo, bool) {
	if _, ok := client.HasExtension(posixRename); !ok {
		return "", nil, false
	}

	info, err := client.Stat(dst)

	if err != nil || !info.Mode().IsRegular() {
		return "", nil, false
	}

	target, ok := followLinks(client, dst, info)

	if !ok || len(path.Base(target))+len(PartSuffix)+1 > maxName {
		return "", nil, false
	}

	return target, info, true
}

func followLinks(client *sftp.Client, dst string, want os.FileInfo) (string, bool) {
	target := dst

	for range maxLinks {
		info, err := client.Lstat(target)

		if err != nil {
			return "", false
		}

		if info.Mode()&os.ModeSymlink == 0 {
			return target, sameFile(info, want)
		}

		dir, err := client.RealPath(path.Dir(target))

		if err != nil {
			return "", false
		}

		link, err := client.ReadLink(target)

		if err != nil {
			return "", false
		}

		target = link

		if !path.IsAbs(link) {
			target = path.Join(dir, link)
		}
	}

	return "", false
}

func sameFile(first, second os.FileInfo) bool {
	return first.Mode() == second.Mode() && first.Size() == second.Size() && first.ModTime().Equal(second.ModTime())
}

func writable(client *sftp.Client, target string) error {
	file, err := client.OpenFile(target, os.O_WRONLY)

	if err != nil {
		return err
	}

	return file.Close()
}

func createPart(client *sftp.Client, part string, original os.FileInfo) (io.WriteCloser, error) {
	client.Remove(part)
	out, err := client.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL)

	if errors.Is(err, os.ErrPermission) {
		return nil, errInPlace
	}

	if err != nil {
		return nil, err
	}

	err = client.Chmod(part, unreadable)

	if err == nil {
		err = keepOwner(client, part, original)
	}

	if err != nil {
		out.Close()
		client.Remove(part)
		return nil, errInPlace
	}

	return out, nil
}

func keepOwner(client *sftp.Client, part string, original os.FileInfo) error {
	info, err := client.Lstat(part)

	if err != nil {
		return err
	}

	mine, known := info.Sys().(*sftp.FileStat)
	theirs, ok := original.Sys().(*sftp.FileStat)

	if !known || !ok || mine.UID == theirs.UID && mine.GID == theirs.GID {
		return nil
	}

	return client.Chown(part, int(theirs.UID), int(theirs.GID))
}
