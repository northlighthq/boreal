package sftp

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pkg/sftp"

	"github.com/northlighthq/windgate/internal/core/transfer"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	uploadSkip = iota
	uploadKeepBoth
	uploadReplace
)

type clash int

const (
	clashNone clash = iota
	clashFile
	clashFolder
	clashMixed
)

func (panel *Panel) uploadPaths(app base.Host, conn *sftpConn, locals []string, cwd string) {
	client := conn.sftp()

	if client == nil {
		app.Toasts().Error("SFTP unavailable", "The session isn't connected.")
		return
	}

	taken := panel.uploading(app, conn)
	always := map[clash]int{}

	for index, local := range locals {
		name := filepath.Base(local)
		remote := path.Join(cwd, name)
		found, err := clashAt(client.Client, local, remote)

		if err != nil {
			app.Toasts().Error("Couldn't upload "+name, err.Error())
			continue
		}

		action, decided := always[found]

		if _, busy := taken[remote]; busy {
			action, decided = uploadKeepBoth, true
		}

		if found != clashNone && !decided {
			var all, ok bool
			action, all, ok = app.AskChoice(clashChoice(name, found, len(locals)-index-1))

			if !ok {
				return
			}

			if all {
				always[found] = action
			}
		}

		if found == clashNone && !decided {
			action = uploadReplace
		}

		if action == uploadSkip {
			continue
		}

		if action == uploadKeepBoth {
			if remote, err = freeName(client.Client, remote, taken); err != nil {
				app.Toasts().Error("Couldn't upload "+name, err.Error())
				continue
			}
		}

		taken[remote] = struct{}{}
		job := &transfer.Job{Kind: transfer.Upload, Name: path.Base(remote), Local: local, Remote: remote}
		job.Replace = found != clashNone && action == uploadReplace
		panel.enqueue(app, conn, job, cwd, nil)
	}
}

func (panel *Panel) uploading(app base.Host, conn *sftpConn) map[string]struct{} {
	out := map[string]struct{}{}

	for _, job := range app.Transfers().Jobs() {
		if job.Kind == transfer.Upload && job.HostID == conn.hostID && !job.Finished() {
			out[job.Remote] = struct{}{}
		}
	}

	return out
}

func clashAt(client *sftp.Client, local, remote string) (clash, error) {
	mine, err := os.Stat(local)

	if err != nil {
		return clashNone, err
	}

	theirs, err := client.Lstat(remote)

	if errors.Is(err, fs.ErrNotExist) {
		return clashNone, nil
	}

	if err != nil {
		return clashNone, err
	}

	if theirs.Mode()&os.ModeSymlink != 0 {
		if target, err := client.Stat(remote); err == nil {
			theirs = target
		}
	}

	switch {
	case mine.IsDir() != theirs.IsDir():
		return clashMixed, nil
	case mine.IsDir():
		return clashFolder, nil
	}

	return clashFile, nil
}

func clashChoice(name string, found clash, left int) base.Choice {
	out := base.Choice{
		Title:   "“" + name + "” already exists",
		Message: "Replacing it overwrites the file on the server. This can't be undone.",
		Actions: []base.ChoiceAction{
			uploadSkip:     {Label: "Skip"},
			uploadKeepBoth: {Label: "Keep both"},
			uploadReplace:  {Label: "Replace", Danger: true},
		},
	}

	switch found {
	case clashFolder:
		out.Message = "Merging the folders overwrites the files on the server that have the same name. This can't be undone."
		out.Actions[uploadReplace].Label = "Merge"
	case clashMixed:
		out.Message = "On the server that name belongs to something of another kind, so it can't be replaced."
		out.Actions = out.Actions[:uploadReplace]
	}

	if left > 0 {
		out.All = fmt.Sprintf("Do the same for the %d left", left)
	}

	return out
}

func freeName(client *sftp.Client, remote string, taken map[string]struct{}) (string, error) {
	ext := path.Ext(remote)
	stem := strings.TrimSuffix(remote, ext)

	if path.Base(stem) == "/" || strings.HasSuffix(stem, "/") {
		stem, ext = remote, ""
	}

	for index := 2; ; index++ {
		candidate := fmt.Sprintf("%s (%d)%s", stem, index, ext)

		if _, busy := taken[candidate]; busy {
			continue
		}

		_, err := client.Lstat(candidate)

		if errors.Is(err, fs.ErrNotExist) {
			return candidate, nil
		}

		if err != nil {
			return "", err
		}
	}
}
