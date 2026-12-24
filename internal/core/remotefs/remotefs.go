package remotefs

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

const (
	MaxRead    = 1 << 20
	MaxWrite   = 1 << 20
	MaxEntries = 500
	newMode    = 0o644
	tmpPrefix  = ".windgate-tmp-"
	sshDir     = ".ssh"
	keysName   = "authorized_keys"
	maxHops    = 40
)

const (
	TypeFile  = "file"
	TypeDir   = "folder"
	TypeLink  = "link"
	TypeOther = "other"
)

var (
	ErrEmptyPath = errors.New("give the path of a file or folder")
	ErrIsDir     = errors.New("this path is a folder, not a file")
	ErrNotDir    = errors.New("this path isn't a folder")
	ErrNoParent  = errors.New("the folder this file would go in doesn't exist")
	ErrExists    = errors.New("the file already exists. Pass overwrite to replace it")
	ErrLink      = errors.New("this path is a link, so Windgate won't overwrite it. Write to the file it points to instead")
	ErrSpecial   = errors.New("this path isn't a regular file, so Windgate won't overwrite it")
	ErrProtected = errors.New("Windgate won't write SSH sign-in files (anything in ~/.ssh or named authorized_keys). Use grant_access and revoke_access to change who can sign in")
	ErrTooBig    = fmt.Errorf("the content is larger than %d KB", MaxWrite>>10)
	ErrShortName = errors.New("Windgate won't write to a path with a Windows short name like SSH~1. Use the full folder and file names")
	errLoop      = errors.New("the path goes through too many links")
	shortName    = regexp.MustCompile(`~[0-9]`)
)

type Entry struct {
	Name     string
	Type     string
	Size     int64
	Mode     fs.FileMode
	Modified time.Time
}

type File struct {
	Path      string
	Size      int64
	Data      []byte
	Truncated bool
}

type Written struct {
	Path    string
	Bytes   int
	Created bool
}

type FS interface {
	List(dir string, limit int) (string, []Entry, bool, error)
	Read(location string, offset int64, limit int) (File, error)
	Write(location string, data []byte, overwrite bool) (Written, error)
}

type remote struct {
	client *sftp.Client
}

func New(client *sftp.Client) FS {
	return remote{client: client}
}

func kind(mode fs.FileMode) string {
	switch {
	case mode.IsDir():
		return TypeDir
	case mode&fs.ModeSymlink != 0:
		return TypeLink
	case mode.IsRegular():
		return TypeFile
	}

	return TypeOther
}

func clean(location string) (string, error) {
	location = strings.TrimSpace(location)

	if location == "" {
		return "", ErrEmptyPath
	}

	return path.Clean(location), nil
}

func (remote remote) List(dir string, limit int) (string, []Entry, bool, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}

	dir, err := clean(dir)

	if err != nil {
		return "", nil, false, err
	}

	real, err := remote.client.RealPath(dir)

	if err != nil {
		return "", nil, false, err
	}

	infos, err := remote.client.ReadDir(real)

	if err != nil {
		if info, serr := remote.client.Stat(real); serr == nil && !info.IsDir() {
			return "", nil, false, ErrNotDir
		}

		return "", nil, false, err
	}

	if limit <= 0 || limit > MaxEntries {
		limit = MaxEntries
	}

	out := make([]Entry, 0, min(len(infos), limit))

	for _, fi := range infos {
		out = append(out, Entry{Name: fi.Name(), Type: kind(fi.Mode()), Size: fi.Size(), Mode: fi.Mode().Perm(), Modified: fi.ModTime()})
	}

	slices.SortFunc(out, func(first, second Entry) int {
		if (first.Type == TypeDir) != (second.Type == TypeDir) {
			if first.Type == TypeDir {
				return -1
			}

			return 1
		}

		return strings.Compare(strings.ToLower(first.Name), strings.ToLower(second.Name))
	})

	if len(out) > limit {
		return real, out[:limit], true, nil
	}

	return real, out, false, nil
}

func (remote remote) Read(location string, offset int64, limit int) (File, error) {
	location, err := clean(location)

	if err != nil {
		return File{}, err
	}

	if limit <= 0 || limit > MaxRead {
		limit = MaxRead
	}

	offset = max(offset, 0)
	real, err := remote.client.RealPath(location)

	if err != nil {
		return File{}, err
	}

	info, err := remote.client.Stat(real)

	if err != nil {
		return File{}, err
	}

	if info.IsDir() {
		return File{}, ErrIsDir
	}

	file, err := remote.client.Open(real)

	if err != nil {
		return File{}, err
	}

	defer file.Close()

	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return File{}, err
	}

	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))

	if err != nil {
		return File{}, err
	}

	out := File{Path: real, Size: info.Size(), Data: data}

	if len(data) > limit {
		out.Data, out.Truncated = data[:limit], true
	}

	return out, nil
}

func separator(letter rune) bool {
	return letter == '/' || letter == '\\'
}

func protected(location string, win bool) error {
	for _, part := range strings.FieldsFunc(strings.ToLower(location), separator) {
		if win {
			if index := strings.IndexByte(part, ':'); index > 0 {
				part = part[:index]
			}

			part = strings.TrimRight(part, ". ")
		}

		if part == sshDir || strings.Contains(part, keysName) {
			return ErrProtected
		}
	}

	return nil
}

func shortNamed(location string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(location, separator), shortName.MatchString)
}

func (remote remote) windows() bool {
	home, err := remote.client.RealPath(".")
	return err == nil && strings.HasPrefix(home, "/") && driveRoot(home[1:])
}

func (remote remote) Write(location string, data []byte, overwrite bool) (Written, error) {
	win := remote.windows()

	if win {
		location = strings.ReplaceAll(location, `\`, "/")
	}

	location, err := clean(location)

	if err != nil {
		return Written{}, err
	}

	if len(data) > MaxWrite {
		return Written{}, ErrTooBig
	}

	if err := protected(location, win); err != nil {
		return Written{}, err
	}

	if win && shortNamed(location) {
		return Written{}, ErrShortName
	}

	base := path.Base(location)

	if base == "." || base == "/" || base == ".." {
		return Written{}, ErrIsDir
	}

	dir, err := remote.resolve(path.Dir(location), win)

	if errors.Is(err, errLoop) {
		return Written{}, err
	}

	if err != nil {
		return Written{}, ErrNoParent
	}

	if info, err := remote.client.Stat(dir); err != nil || !info.IsDir() {
		return Written{}, ErrNoParent
	}

	target := path.Join(dir, base)

	if err := protected(target, win); err != nil {
		return Written{}, err
	}

	mode, created := fs.FileMode(newMode), false
	info, err := remote.client.Lstat(target)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		created = true
	case err != nil:
		return Written{}, err
	case info.Mode()&fs.ModeSymlink != 0:
		return Written{}, ErrLink
	case info.IsDir():
		return Written{}, ErrIsDir
	case !info.Mode().IsRegular():
		return Written{}, ErrSpecial
	case !overwrite:
		return Written{}, ErrExists
	default:
		mode = info.Mode().Perm()
	}

	tmp, err := remote.temp(dir, data, mode)

	if err != nil {
		return Written{}, err
	}

	if err := remote.client.PosixRename(tmp, target); err != nil {
		remote.client.Remove(tmp)
		return Written{}, err
	}

	return Written{Path: target, Bytes: len(data), Created: created}, nil
}

func split(location string) (string, []string) {
	root := "/"

	if !strings.HasPrefix(location, "/") {
		root, location, _ = strings.Cut(location, "/")
	}

	var parts []string

	for part := range strings.SplitSeq(location, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}

	return root, parts
}

func letter(value byte) bool {
	char := value | 0x20
	return char >= 'a' && char <= 'z'
}

func drivePath(text string) bool {
	return len(text) >= 3 && letter(text[0]) && text[1] == ':' && (text[2] == '\\' || text[2] == '/')
}

func driveRoot(text string) bool {
	return len(text) == 2 && letter(text[0]) && text[1] == ':' || drivePath(text)
}

func windowsTarget(text string) string {
	folder := text

	for _, prefix := range []string{`\\?\`, `\??\`} {
		folder = strings.TrimPrefix(folder, prefix)
	}

	if !drivePath(folder) {
		return text
	}

	return "/" + strings.ReplaceAll(folder, `\`, "/")
}

func (remote remote) resolve(location string, win bool) (string, error) {
	abs, err := remote.client.RealPath(location)

	if err != nil {
		return "", err
	}

	root, parts := split(path.Clean(abs))
	cur, hops := root, 0

	for len(parts) > 0 {
		part := parts[0]
		parts = parts[1:]

		if part == ".." {
			cur = path.Dir(cur)
			continue
		}

		next := path.Join(cur, part)
		info, err := remote.client.Lstat(next)

		if err != nil {
			return "", err
		}

		if info.Mode()&fs.ModeSymlink == 0 {
			cur = next
			continue
		}

		if hops++; hops > maxHops {
			return "", errLoop
		}

		target, err := remote.client.ReadLink(next)

		if err != nil {
			return "", err
		}

		target = windowsTarget(target)

		if win {
			target = strings.ReplaceAll(target, `\`, "/")
		}

		if !path.IsAbs(target) {
			target = path.Join(cur, target)
		}

		var rest []string
		cur, rest = split(path.Clean(target))
		parts = append(rest, parts...)
	}

	return cur, nil
}

func (remote remote) temp(dir string, data []byte, mode fs.FileMode) (string, error) {
	var raw [8]byte
	rand.Read(raw[:])
	tmp := path.Join(dir, tmpPrefix+hex.EncodeToString(raw[:]))
	file, err := remote.client.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)

	if err != nil {
		return "", err
	}

	cherr := remote.client.Chmod(tmp, mode)
	var werr error

	if cherr == nil {
		_, werr = file.Write(data)
	}

	if err := errors.Join(cherr, werr, file.Close()); err != nil {
		remote.client.Remove(tmp)
		return "", err
	}

	return tmp, nil
}
