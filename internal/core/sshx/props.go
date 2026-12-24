package sshx

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

const (
	passwdFile  = "/etc/passwd"
	groupFile   = "/etc/group"
	maxNameFile = 4 << 20
	execBits    = 0o111
)

var errPathRequired = errors.New("sftp: empty path")

type treeErrors struct {
	first  error
	failed int
}

func (failures *treeErrors) add(err error) {
	if err == nil {
		return
	}

	if failures.first == nil {
		failures.first = err
	}

	failures.failed++
}

func (failures *treeErrors) err() error {
	if failures.failed <= 1 {
		return failures.first
	}

	return fmt.Errorf("%d items couldn't be changed, the first one: %w", failures.failed, failures.first)
}

type Props struct {
	Path     string
	Mode     os.FileMode
	UID, GID uint32
	Size     int64
	ModTime  time.Time
	Accessed time.Time
	IsDir    bool
	IsLink   bool
	Target   string
}

type Names struct {
	Users  map[uint32]string
	Groups map[uint32]string
}

func (names Names) User(id uint32) string {
	if name, ok := names.Users[id]; ok {
		return name
	}

	return strconv.FormatUint(uint64(id), 10)
}

func (names Names) Group(id uint32) string {
	if name, ok := names.Groups[id]; ok {
		return name
	}

	return strconv.FormatUint(uint64(id), 10)
}

func (names Names) UserID(text string) (uint32, bool) {
	return lookup(names.Users, text)
}

func (names Names) GroupID(text string) (uint32, bool) {
	return lookup(names.Groups, text)
}

func lookup(names map[uint32]string, text string) (uint32, bool) {
	text = strings.TrimSpace(text)

	if id, err := strconv.ParseUint(text, 10, 32); err == nil {
		return uint32(id), true
	}

	for id, name := range names {
		if name == text {
			return id, true
		}
	}

	return 0, false
}

func (files *SFTP) Props(path string) (Props, error) {
	if path == "" {
		return Props{}, errPathRequired
	}

	fi, err := files.Lstat(path)

	if err != nil {
		return Props{}, err
	}

	pr := Props{Path: path, Mode: fi.Mode(), Size: fi.Size(), ModTime: fi.ModTime(), IsDir: fi.IsDir(), IsLink: fi.Mode()&os.ModeSymlink != 0}

	if st, ok := fi.Sys().(*sftp.FileStat); ok {
		pr.UID, pr.GID = st.UID, st.GID
		pr.Accessed = time.Unix(int64(st.Atime), 0)
	}

	if !pr.IsLink {
		return pr, nil
	}

	pr.Target, _ = files.ReadLink(path)

	if info, err := files.Stat(path); err == nil {
		pr.IsDir, pr.Mode = info.IsDir(), info.Mode()|os.ModeSymlink

		if st, ok := info.Sys().(*sftp.FileStat); ok {
			pr.UID, pr.GID = st.UID, st.GID
		}
	}

	return pr, nil
}

func (files *SFTP) Names() Names {
	return Names{Users: files.idFile(passwdFile, 2), Groups: files.idFile(groupFile, 2)}
}

func (files *SFTP) idFile(name string, field int) map[uint32]string {
	out := map[uint32]string{}
	file, err := files.Open(name)

	if err != nil {
		return out
	}

	defer file.Close()

	return parseIDs(bufio.NewScanner(io.LimitReader(file, maxNameFile)), field)
}

func parseIDs(sc *bufio.Scanner, field int) map[uint32]string {
	out := map[uint32]string{}

	for sc.Scan() {
		parts := strings.Split(sc.Text(), ":")

		if len(parts) <= field || strings.HasPrefix(parts[0], "#") {
			continue
		}

		id, err := strconv.ParseUint(parts[field], 10, 32)

		if err != nil {
			continue
		}

		if _, ok := out[uint32(id)]; !ok {
			out[uint32(id)] = parts[0]
		}
	}

	return out
}

type DirUsage struct {
	Size     int64
	Files    int
	Folders  int
	Complete bool
}

func (files *SFTP) DirSize(ctx context.Context, path string, limit int, progress func(DirUsage)) (DirUsage, error) {
	var dirUsage DirUsage
	walker := files.Walk(path)

	for walker.Step() {
		if ctx.Err() != nil {
			return dirUsage, ctx.Err()
		}

		if walker.Err() != nil {
			continue
		}

		if walker.Path() == path {
			continue
		}

		fi := walker.Stat()

		switch {
		case fi.IsDir():
			dirUsage.Folders++
		case fi.Mode().IsRegular():
			dirUsage.Files++
			dirUsage.Size += fi.Size()
		}

		if dirUsage.Files+dirUsage.Folders >= limit {
			return dirUsage, nil
		}

		if progress != nil && (dirUsage.Files+dirUsage.Folders)%500 == 0 {
			progress(dirUsage)
		}
	}

	dirUsage.Complete = true
	return dirUsage, nil
}

func (files *SFTP) ChmodTree(path string, mode os.FileMode, recursive bool) error {
	if err := files.Chmod(path, mode); err != nil {
		return err
	}

	if !recursive {
		return nil
	}

	var errs treeErrors
	walker := files.Walk(path)

	for walker.Step() {
		if walker.Path() == path {
			continue
		}

		if walker.Err() != nil {
			errs.add(walker.Err())
			continue
		}

		fi := walker.Stat()

		if fi.Mode()&os.ModeSymlink != 0 {
			continue
		}

		errs.add(files.Chmod(walker.Path(), TreeMode(mode, fi.IsDir(), fi.Mode())))
	}

	return errs.err()
}

func TreeMode(mode os.FileMode, dir bool, current os.FileMode) os.FileMode {
	if dir || current.Perm()&execBits != 0 {
		return mode
	}

	return mode &^ execBits
}

func (files *SFTP) ChownTree(path string, uid, gid uint32, recursive bool) error {
	if err := files.Chown(path, int(uid), int(gid)); err != nil {
		return err
	}

	if !recursive {
		return nil
	}

	var errs treeErrors
	walker := files.Walk(path)

	for walker.Step() {
		if walker.Path() == path {
			continue
		}

		if walker.Err() != nil {
			errs.add(walker.Err())
			continue
		}

		if walker.Stat().Mode()&os.ModeSymlink != 0 {
			continue
		}

		errs.add(files.Chown(walker.Path(), int(uid), int(gid)))
	}

	return errs.err()
}

func FormatMode(mode os.FileMode) string {
	count := uint64(mode.Perm())

	if mode&os.ModeSetuid != 0 {
		count |= 0o4000
	}

	if mode&os.ModeSetgid != 0 {
		count |= 0o2000
	}

	if mode&os.ModeSticky != 0 {
		count |= 0o1000
	}

	text := strconv.FormatUint(count, 8)

	for len(text) < 3 {
		text = "0" + text
	}

	return text
}

func ParseMode(text string) (os.FileMode, bool) {
	text = strings.TrimSpace(text)

	if len(text) < 3 || len(text) > 4 {
		return 0, false
	}

	number, err := strconv.ParseUint(text, 8, 32)

	if err != nil {
		return 0, false
	}

	fileMode := os.FileMode(number & 0o777)

	if number&0o4000 != 0 {
		fileMode |= os.ModeSetuid
	}

	if number&0o2000 != 0 {
		fileMode |= os.ModeSetgid
	}

	if number&0o1000 != 0 {
		fileMode |= os.ModeSticky
	}

	return fileMode, true
}
