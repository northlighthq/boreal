package sftp

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/effect"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/format"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/transfer"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/open"
)

const ()

const jobHeight = unit.Dp(30)

type jobRow struct {
	cancel, retry, reveal widget.Clickable
	hover                 gesture.Hover
	appear                kit.Anim
	filled                kit.Anim
	finished              time.Time
	watched               bool
}

func (panel *Panel) enqueue(app base.Host, conn *sftpConn, job *transfer.Job, reload string, after func(*transfer.Job)) {
	client := conn.sftp()

	if client == nil {
		app.Toasts().Error("SFTP unavailable", "The session isn't connected.")
		return
	}

	if job.HostID == "" {
		job.HostID = conn.hostID
	}

	app.Transfers().Add(client.Client, job, func(job *transfer.Job) {
		switch job.State() {
		case transfer.Done:
			if after == nil {
				panel.announce(app, job)
			}
		case transfer.Failed:
			if job.Local == "" {
				app.Toasts().Error("Transfer failed: "+job.Name, job.Err().Error())
				break
			}

			app.Toasts().ErrorAction("Transfer failed: "+job.Name, job.Err().Error(), "Retry", func() {
				panel.enqueue(app, conn, again(job), reload, after)
				app.Invalidate()
			})
		}

		if reload != "" && job.State() == transfer.Done {
			panel.refresh(app, conn, reload)
		}

		if after != nil && job.State() == transfer.Done {
			after(job)
		}
	})
}

func again(job *transfer.Job) *transfer.Job {
	return &transfer.Job{Kind: job.Kind, Name: job.Name, Local: job.Local, Remote: job.Remote, HostID: job.HostID, Resume: true, Replace: job.Replace}
}

func (panel *Panel) announce(app base.Host, job *transfer.Job) {
	done, _ := job.Progress()

	if job.Kind == transfer.Download {
		app.Toasts().Success("Downloaded "+job.Name, size(done, job.Files()))
		return
	}

	panel.uploaded.Add(1)

	if busyUploads(app.Transfers().Jobs()) {
		return
	}

	switch letter := panel.uploaded.Swap(0); {
	case letter == 1:
		app.Toasts().Success("Uploaded "+job.Name, size(done, job.Files()))
	case letter > 1:
		app.Toasts().Success("Uploaded "+plural(int(letter), "item"), "Everything is on the server.")
	}
}

func busyUploads(jobs []*transfer.Job) bool {
	return slices.ContainsFunc(jobs, func(job *transfer.Job) bool { return job.Kind == transfer.Upload && !job.Finished() })
}

func folderOf(local string) string {
	if info, err := os.Stat(local); err == nil && info.IsDir() {
		return local
	}

	return filepath.Dir(local)
}

func size(count, files int64) string {
	if files > 1 {
		return fmt.Sprintf("%s in %d files", format.Size(count), files)
	}

	return format.Size(count)
}

func (panel *Panel) UploadDropped(sessID string, paths []string) {
	app := panel.app
	var conn *sftpConn

	for range 100 {
		conn = panel.connFor(sessID)

		if conn != nil {
			if cwd, _, loading, _ := conn.snapshot(); cwd != "" && !loading {
				break
			}
		}

		app.Invalidate()
		time.Sleep(50 * time.Millisecond)
	}

	if conn == nil || conn.sftp() == nil {
		app.Toasts().Error("SFTP unavailable", "Couldn't open SFTP in this session.")
		return
	}

	cwd, _, _, _ := conn.snapshot()

	panel.uploadPaths(app, conn, paths, cwd)
}

func (panel *Panel) uploadFiles(app base.Host, conn *sftpConn, cwd string) {
	files, err := app.Explorer().ChooseFiles()

	if err != nil {
		return
	}

	var locals []string

	for _, reader := range files {
		named, ok := reader.(*os.File)
		reader.Close()

		if !ok {
			app.Toasts().Error("Couldn't upload", "The file picker didn't return a file on disk.")
			continue
		}

		locals = append(locals, named.Name())
	}

	panel.uploadPaths(app, conn, locals, cwd)
}

func (panel *Panel) downloadFile(app base.Host, conn *sftpConn, src string) {
	name := transfer.SafeName(path.Base(src))
	writer, err := app.Explorer().CreateFile(name)

	if err != nil {
		return
	}

	if file, ok := writer.(*os.File); ok {
		file.Close()
		panel.enqueue(app, conn, &transfer.Job{Kind: transfer.Download, Name: name, Remote: src, Local: file.Name()}, "", nil)
		return
	}

	panel.enqueue(app, conn, &transfer.Job{Kind: transfer.Download, Name: name, Remote: src, Writer: writer}, "", nil)
}

func (panel *Panel) resumePending(app base.Host, conn *sftpConn) {
	saved := app.Transfers().TakePending(conn.hostID)

	if len(saved) == 0 {
		return
	}

	for _, pending := range saved {
		panel.enqueue(app, conn, pending.Job(), "", nil)
	}

	app.Toasts().Info("Resuming transfers", fmt.Sprintf("%d interrupted transfers continue where they stopped.", len(saved)))
}

func (panel *Panel) saveToDownloads(app base.Host, conn *sftpConn, name, src string) {
	home, err := os.UserHomeDir()

	if err != nil {
		app.Toasts().Error("Couldn't download", err.Error())
		return
	}

	name = transfer.SafeName(name)
	dst := unique(filepath.Join(home, "Downloads", name))

	panel.enqueue(app, conn, &transfer.Job{Kind: transfer.Download, Name: name, Remote: src, Local: dst}, "", func(job *transfer.Job) {
		done, _ := job.Progress()
		app.Toasts().SuccessAction("Downloaded "+name, size(done, job.Files())+" · saved in Downloads", "Open folder", func() { open.File(folderOf(dst)) })
	})
}

func unique(location string) string {
	if _, err := os.Stat(location); os.IsNotExist(err) {
		return location
	}

	ext := filepath.Ext(location)
	base := strings.TrimSuffix(location, ext)

	for index := 2; ; index++ {
		text := fmt.Sprintf("%s (%d)%s", base, index, ext)

		if _, err := os.Stat(text); os.IsNotExist(err) {
			return text
		}
	}
}

func (panel *Panel) jobRow(app base.Host, gtx Context, job *transfer.Job, jobRow *jobRow, mixed bool) Dimensions {
	ui := app.Kit()
	th := ui.Th
	done, total := job.Progress()
	state := job.State()

	if !job.Finished() {
		jobRow.watched = true
	}

	if job.Finished() && jobRow.finished.IsZero() && jobRow.watched {
		jobRow.finished = gtx.Now
	}

	if jobRow.reveal.Clicked(gtx) {
		open.File(folderOf(job.Local))
	}

	fraction := float32(0)

	if total > 0 {
		fraction = float32(done) / float32(total)
	}

	row := effect.Row{Style: rowStyle(app.Settings().UploadEffect), Name: job.Name, Size: total, Shown: jobRow.filled.Animate(gtx, fraction, flightFill)}
	row.Waiting, row.Done = state == transfer.Queued, job.Finished()

	hovered := jobRow.hover.Update(gtx.Source)

	button := func(gtx Context, clk *widget.Clickable, icon *icons.Icon, label string) Dimensions {
		gtx.Constraints.Min = image.Point{}
		return tipped(ui, gtx, clk, label, "", kit.TipAbove, func(Context) Dimensions { return ui.IconButtonSized(gtx, clk, icon, false, 22, 14, th.TextMuted) })
	}

	small := func(gtx Context, tint color.NRGBA, text string) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: tint, MaxLines: 2}, text)
	}

	trailing := func(gtx Context) Dimensions {
		gtx.Constraints.Min = image.Point{}

		switch {
		case hovered && !job.Finished():
			return button(gtx, &jobRow.cancel, icons.Close, "Cancel")
		case state == transfer.Failed && retryable(job):
			return quietButton(ui, gtx, &jobRow.retry, "Retry")
		case hovered && state == transfer.Done && job.Kind == transfer.Download && job.Local != "" && !job.Transient:
			return button(gtx, &jobRow.reveal, icons.FolderOpen, "Open folder")
		case state == transfer.Done:
			return small(gtx, th.TextMuted, format.Size(done))
		case state == transfer.Cancelled:
			return small(gtx, th.TextFaint, "Cancelled")
		case state == transfer.Failed:
			return Dimensions{}
		}

		return row.Detail(ui, gtx)
	}

	grown := jobRow.appear.Animate(gtx, 1, kit.Slow)
	rec := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 4, Right: 4}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(jobHeight)

		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return jobIcon(gtx, th, job, jobRow, row, mixed) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = 0

				if state != transfer.Failed {
					return row.Label(ui, gtx)
				}

				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(kit.Gap(5)),
					layout.Rigid(func(gtx Context) Dimensions { return row.Label(ui, gtx) }),
					layout.Rigid(func(gtx Context) Dimensions { return small(gtx, th.Danger, job.Err().Error()) }),
					layout.Rigid(kit.Gap(5)),
				)
			}),
			layout.Rigid(kit.Gap(8)),
			layout.Rigid(trailing),
		)
	})
	call := rec.Stop()
	dims.Size.Y = int(float32(dims.Size.Y) * grown)
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, grown).Pop()
	jobRow.hover.Add(gtx.Ops)
	lit := ui.Hover(gtx, kit.Key(jobRow, 1), hovered)
	kit.RRect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(th.RadiusSmall), kit.Fade(th.Hover, lit))
	call.Add(gtx.Ops)
	return dims
}

func retryable(job *transfer.Job) bool {
	return job.Local != "" && !job.Transient
}

func (panel *Panel) sendAgain(app base.Host, job *transfer.Job) {
	conn := panel.connFrom(job.HostID)

	if conn == nil {
		app.Toasts().Error("Couldn't retry "+job.Name, "Open SFTP on its host first.")
		return
	}

	reload := ""

	if job.Kind == transfer.Upload {
		reload = path.Dir(job.Remote)
	}

	panel.enqueue(app, conn, again(job), reload, nil)
}

func rowStyle(chosen string) string {
	switch chosen {
	case config.UploadBlocks, config.UploadLine:
		return config.UploadGlow
	}

	return chosen
}

func jobIcon(gtx Context, th *theme.Theme, job *transfer.Job, jobRow *jobRow, row effect.Row, mixed bool) Dimensions {
	switch job.State() {
	case transfer.Failed:
		return icons.Error.Layout(gtx, 16, th.Danger)
	case transfer.Cancelled:
		return icons.Close.Layout(gtx, 16, th.TextFaint)
	case transfer.Done:
		return poppedCheck(gtx, 16, th.Success, gtx.Now.Sub(jobRow.finished))
	}

	if mixed {
		return row.Icon(gtx, th, directionIcon(job.Kind), th.TextMuted)
	}

	icon, tint := entryStyle(th, sshx.Entry{Name: job.Name, IsDir: job.Files() > 1})
	return row.Icon(gtx, th, icon, tint)
}

func (panel *Panel) pendingRow(app base.Host, gtx Context, saved transfer.Saved, dismiss *widget.Clickable) Dimensions {
	ui := app.Kit()
	th := ui.Th
	host := "its host"

	if candidate, ok := app.Vault().Host(saved.HostID); ok {
		host = candidate.Title()
	}

	return layout.Inset{Left: 4, Right: 4, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return directionIcon(saved.Kind).Layout(gtx, 16, th.TextFaint) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, saved.Name)
					}),
					layout.Rigid(kit.Gap(4)),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextMuted, MaxLines: 2}, "Interrupted · resumes when you open SFTP on "+host)
					}),
				)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.IconButtonSized(gtx, dismiss, icons.Close, false, 24, 14, th.TextMuted)
			}),
		)
	})
}

func (panel *Panel) downloadEntries(app base.Host, conn *sftpConn, cwd string, picked []sshx.Entry) {
	if len(picked) == 1 && !picked[0].Folder() {
		go panel.downloadFile(app, conn, path.Join(cwd, picked[0].Name))
		return
	}

	go func() {
		for _, entry := range picked {
			full := path.Join(cwd, entry.Name)

			if entry.LinkDir {
				real, err := conn.sftp().RealPath(full)

				if err != nil {
					app.Toasts().Error("Couldn't download "+entry.Name, err.Error())
					continue
				}

				full = real
			}

			panel.saveToDownloads(app, conn, entry.Name, full)
		}
	}()
}

func (panel *Panel) Ready(sessID string) bool {
	conn := panel.connFor(sessID)

	if conn == nil {
		return false
	}

	cwd, _, loading, _ := conn.snapshot()
	return conn.sftp() != nil && cwd != "" && !loading
}
