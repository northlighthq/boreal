package transfer

import (
	"bytes"
	"io"
	"os"

	"github.com/pkg/sftp"
)

const (
	PartSuffix = ".windgate-part"
	verifySize = 64 << 10
)

func localResume(part string, remote io.ReaderAt, size int64) int64 {
	file, err := os.Open(part)

	if err != nil {
		return 0
	}

	defer file.Close()

	fi, err := file.Stat()

	if err != nil || fi.Size() == 0 || fi.Size() > size {
		return 0
	}

	if !sameTail(file, remote, fi.Size()) {
		return 0
	}

	return fi.Size()
}

func remoteResume(client *sftp.Client, local *os.File, dst string) int64 {
	lfi, err := local.Stat()

	if err != nil {
		return 0
	}

	rfi, err := client.Stat(dst)

	if err != nil || rfi.Size() == 0 || rfi.Size() > lfi.Size() {
		return 0
	}

	file, err := client.Open(dst)

	if err != nil {
		return 0
	}

	defer file.Close()

	if !sameTail(local, file, rfi.Size()) {
		return 0
	}

	return rfi.Size()
}

func sameTail(first, second io.ReaderAt, end int64) bool {
	count := min(end, verifySize)
	left, right := make([]byte, count), make([]byte, count)

	if _, err := io.ReadFull(io.NewSectionReader(first, end-count, count), left); err != nil {
		return false
	}

	if _, err := io.ReadFull(io.NewSectionReader(second, end-count, count), right); err != nil {
		return false
	}

	return bytes.Equal(left, right)
}
