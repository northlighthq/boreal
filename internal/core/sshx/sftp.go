package sshx

import (
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
)

type Entry struct {
	Name    string
	Size    int64
	Mode    os.FileMode
	ModTime time.Time
	IsDir   bool
	LinkDir bool
	Target  string
}

const linkLookups = 8

func (entry Entry) Folder() bool {
	return entry.IsDir || entry.LinkDir
}

type SFTP struct {
	*sftp.Client
}

func OpenSFTP(client *Client) (*SFTP, error) {
	sc, err := sftp.NewClient(client.Client)

	if err != nil {
		return nil, err
	}

	return &SFTP{Client: sc}, nil
}

func (files *SFTP) List(dir string) ([]Entry, error) {
	infos, err := files.ReadDir(dir)

	if err != nil {
		return nil, err
	}

	out := make([]Entry, 0, len(infos))

	for _, fi := range infos {
		out = append(out, Entry{
			Name:    fi.Name(),
			Size:    fi.Size(),
			Mode:    fi.Mode(),
			ModTime: fi.ModTime(),
			IsDir:   fi.IsDir(),
		})
	}

	files.followLinks(dir, out)

	sort.Slice(out, func(index, next int) bool {
		if out[index].Folder() != out[next].Folder() {
			return out[index].Folder()
		}

		return strings.ToLower(out[index].Name) < strings.ToLower(out[next].Name)
	})
	return out, nil
}

func (files *SFTP) followLinks(dir string, entries []Entry) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, linkLookups)

	for index := range entries {
		entry := &entries[index]

		if entry.Mode&os.ModeSymlink == 0 {
			continue
		}

		wg.Add(1)
		slots <- struct{}{}

		go func() {
			defer func() {
				<-slots
				wg.Done()
			}()

			full := path.Join(dir, entry.Name)
			entry.Target, _ = files.ReadLink(full)

			if fi, err := files.Stat(full); err == nil {
				entry.LinkDir = fi.IsDir()
			}
		}()
	}

	wg.Wait()
}

func (files *SFTP) Upload(reader io.Reader, dst string) (int64, error) {
	file, err := files.Create(dst)

	if err != nil {
		return 0, err
	}

	defer file.Close()

	return io.Copy(file, reader)
}

func (files *SFTP) Download(src string, writer io.Writer) (int64, error) {
	file, err := files.Open(src)

	if err != nil {
		return 0, err
	}

	defer file.Close()

	return file.WriteTo(writer)
}

func (files *SFTP) RemoveAll(location string) error {
	fi, err := files.Lstat(location)

	if err != nil {
		return err
	}

	if !fi.IsDir() {
		return files.Remove(location)
	}

	entries, err := files.ReadDir(location)

	if err != nil {
		return err
	}

	for _, info := range entries {
		if err := files.RemoveAll(path.Join(location, info.Name())); err != nil {
			return err
		}
	}

	return files.RemoveDirectory(location)
}
