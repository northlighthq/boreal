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

func (j *Job) replaceFile(in *os.File, dst string) error {
	target, info, ok := replaceable(j.client, dst)

	if !ok {
		return errInPlace
	}

	if err := writable(j.client, target); err != nil {
		return err
	}

	part := path.Join(path.Dir(target), "."+path.Base(target)+PartSuffix)
	out, err := createPart(j.client, part, info)

	if err != nil {
		return err
	}

	before := j.done.Load()
	err = j.copy(out, in)

	if cerr := out.Close(); err == nil {
		err = cerr
	}

	if err == nil {
		err = j.ctx.Err()
	}

	if err != nil {
		j.client.Remove(part)
		return err
	}

	err = j.client.Chmod(part, info.Mode())

	if err == nil {
		err = j.client.PosixRename(part, target)
	}

	if err != nil {
		j.client.Remove(part)
		j.done.Store(before)
		return errInPlace
	}

	return nil
}

func replaceable(c *sftp.Client, dst string) (string, os.FileInfo, bool) {
	if _, ok := c.HasExtension(posixRename); !ok {
		return "", nil, false
	}

	info, err := c.Stat(dst)

	if err != nil || !info.Mode().IsRegular() {
		return "", nil, false
	}

	target, ok := followLinks(c, dst, info)

	if !ok || len(path.Base(target))+len(PartSuffix)+1 > maxName {
		return "", nil, false
	}

	return target, info, true
}

func followLinks(c *sftp.Client, dst string, want os.FileInfo) (string, bool) {
	target := dst

	for range maxLinks {
		info, err := c.Lstat(target)

		if err != nil {
			return "", false
		}

		if info.Mode()&os.ModeSymlink == 0 {
			return target, sameFile(info, want)
		}

		dir, err := c.RealPath(path.Dir(target))

		if err != nil {
			return "", false
		}

		link, err := c.ReadLink(target)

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

func sameFile(a, b os.FileInfo) bool {
	return a.Mode() == b.Mode() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func writable(c *sftp.Client, target string) error {
	f, err := c.OpenFile(target, os.O_WRONLY)

	if err != nil {
		return err
	}

	return f.Close()
}

func createPart(c *sftp.Client, part string, original os.FileInfo) (io.WriteCloser, error) {
	c.Remove(part)
	out, err := c.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL)

	if errors.Is(err, os.ErrPermission) {
		return nil, errInPlace
	}

	if err != nil {
		return nil, err
	}

	err = c.Chmod(part, unreadable)

	if err == nil {
		err = keepOwner(c, part, original)
	}

	if err != nil {
		out.Close()
		c.Remove(part)
		return nil, errInPlace
	}

	return out, nil
}

func keepOwner(c *sftp.Client, part string, original os.FileInfo) error {
	info, err := c.Lstat(part)

	if err != nil {
		return err
	}

	mine, known := info.Sys().(*sftp.FileStat)
	theirs, ok := original.Sys().(*sftp.FileStat)

	if !known || !ok || mine.UID == theirs.UID && mine.GID == theirs.GID {
		return nil
	}

	return c.Chown(part, int(theirs.UID), int(theirs.GID))
}
