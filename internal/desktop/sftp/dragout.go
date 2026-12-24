package sftp

import (
	"errors"
	"image"
	"io"
	"path"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/transfer"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/dragdrop"
)

const (
	dragOutThreshold = 10
	dragOutMaxFiles  = 10_000
)

var errTooManyFiles = errors.New("the folder has more than 10,000 items: download it instead")

type dragTrack struct {
	start f32.Point
	down  bool
	fired bool
}

func (panel *Panel) trackDrag(app base.Host, gtx Context, conn *sftpConn, cwd string, entry sshx.Entry, size image.Point) {
	if panel.drags == nil {
		panel.drags = map[string]*dragTrack{}
	}

	drag := panel.drags[entry.Name]

	if drag == nil {
		drag = &dragTrack{}
		panel.drags[entry.Name] = drag
	}

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: drag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})

		if !ok {
			break
		}

		pe, ok := ev.(pointer.Event)

		if !ok {
			continue
		}

		switch pe.Kind {
		case pointer.Press:
			if pe.Buttons.Contain(pointer.ButtonPrimary) {
				drag.start, drag.down, drag.fired = pe.Position, true, false
			}
		case pointer.Drag:
			point := pe.Position.Sub(drag.start)

			if drag.down && !drag.fired && point.X*point.X+point.Y*point.Y > float32(gtx.Dp(dragOutThreshold)*gtx.Dp(dragOutThreshold)) {
				drag.fired = true
				panel.dragOut(app, conn, cwd, entry)
			}
		case pointer.Release, pointer.Cancel:
			drag.down = false
		}
	}

	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, drag)
}

func (panel *Panel) dragOut(app base.Host, conn *sftpConn, cwd string, entry sshx.Entry) {
	client := conn.sftp()

	if client == nil {
		return
	}

	full := path.Join(cwd, entry.Name)
	root := transfer.SafeName(entry.Name)

	if !entry.IsDir {
		app.DragOut([]dragdrop.VirtualFile{remoteFile(client, full, root, entry.Size, entry.ModTime)})
		return
	}

	go func() {
		files, err := remoteTree(client, full, root)

		if err != nil {
			app.Toasts().Error("Couldn't drag the folder out", err.Error())
			return
		}

		app.DragOut(files)
	}()
}

func remoteFile(client *sshx.SFTP, remote, name string, size int64, mod time.Time) dragdrop.VirtualFile {
	return dragdrop.VirtualFile{
		Name:    name,
		Size:    size,
		ModTime: mod,
		Open:    func() (io.ReadSeekCloser, error) { return client.Open(remote) },
	}
}

func remoteTree(client *sshx.SFTP, remote, root string) ([]dragdrop.VirtualFile, error) {
	files := []dragdrop.VirtualFile{{Name: root, Dir: true}}
	walker := client.Walk(remote)

	for walker.Step() {
		if err := walker.Err(); err != nil {
			return nil, err
		}

		if walker.Path() == remote {
			continue
		}

		if len(files) >= dragOutMaxFiles {
			return nil, errTooManyFiles
		}

		rel, ok := strings.CutPrefix(walker.Path(), remote+"/")

		if !ok {
			continue
		}

		parts := strings.Split(rel, "/")

		for index := range parts {
			parts[index] = transfer.SafeName(parts[index])
		}

		name := root + `\` + strings.Join(parts, `\`)
		fi := walker.Stat()

		switch {
		case fi.IsDir():
			files = append(files, dragdrop.VirtualFile{Name: name, Dir: true, ModTime: fi.ModTime()})
		case fi.Mode().IsRegular():
			files = append(files, remoteFile(client, walker.Path(), name, fi.Size(), fi.ModTime()))
		}
	}

	return files, nil
}
