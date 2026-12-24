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

func (p *Panel) enqueue(a base.Host, c *sftpConn, j *transfer.Job, reload string, after func(*transfer.Job)) {
	client := c.sftp()

	if client == nil {
		a.Toasts().Error("SFTP unavailable", "The session isn't connected.")
		return
	}

	if j.HostID == "" {
		j.HostID = c.hostID
	}

	a.Transfers().Add(client.Client, j, func(j *transfer.Job) {
		switch j.State() {
		case transfer.Done:
			if after == nil {
				p.announce(a, j)
			}
		case transfer.Failed:
			if j.Local == "" {
				a.Toasts().Error("Transfer failed: "+j.Name, j.Err().Error())
				break
			}

			a.Toasts().ErrorAction("Transfer failed: "+j.Name, j.Err().Error(), "Retry", func() {
				p.enqueue(a, c, again(j), reload, after)
				a.Invalidate()
			})
		}

		if reload != "" && j.State() == transfer.Done {
			p.refresh(a, c, reload)
		}

		if after != nil && j.State() == transfer.Done {
			after(j)
		}
	})
}

func again(j *transfer.Job) *transfer.Job {
	return &transfer.Job{Kind: j.Kind, Name: j.Name, Local: j.Local, Remote: j.Remote, HostID: j.HostID, Resume: true, Replace: j.Replace}
}

func (p *Panel) announce(a base.Host, j *transfer.Job) {
	done, _ := j.Progress()

	if j.Kind == transfer.Download {
		a.Toasts().Success("Downloaded "+j.Name, size(done, j.Files()))
		return
	}

	p.uploaded.Add(1)

	if busyUploads(a.Transfers().Jobs()) {
		return
	}

	switch n := p.uploaded.Swap(0); {
	case n == 1:
		a.Toasts().Success("Uploaded "+j.Name, size(done, j.Files()))
	case n > 1:
		a.Toasts().Success("Uploaded "+plural(int(n), "item"), "Everything is on the server.")
	}
}

func busyUploads(jobs []*transfer.Job) bool {
	return slices.ContainsFunc(jobs, func(j *transfer.Job) bool { return j.Kind == transfer.Upload && !j.Finished() })
}

func folderOf(local string) string {
	if info, err := os.Stat(local); err == nil && info.IsDir() {
		return local
	}

	return filepath.Dir(local)
}

func size(n, files int64) string {
	if files > 1 {
		return fmt.Sprintf("%s in %d files", format.Size(n), files)
	}

	return format.Size(n)
}

func (p *Panel) UploadDropped(sessID string, paths []string) {
	a := p.h
	var c *sftpConn

	for range 100 {
		c = p.connFor(sessID)

		if c != nil {
			if cwd, _, loading, _ := c.snapshot(); cwd != "" && !loading {
				break
			}
		}

		a.Invalidate()
		time.Sleep(50 * time.Millisecond)
	}

	if c == nil || c.sftp() == nil {
		a.Toasts().Error("SFTP unavailable", "Couldn't open SFTP in this session.")
		return
	}

	cwd, _, _, _ := c.snapshot()

	p.uploadPaths(a, c, paths, cwd)
}

func (p *Panel) uploadFiles(a base.Host, c *sftpConn, cwd string) {
	files, err := a.Explorer().ChooseFiles()

	if err != nil {
		return
	}

	var locals []string

	for _, f := range files {
		named, ok := f.(*os.File)
		f.Close()

		if !ok {
			a.Toasts().Error("Couldn't upload", "The file picker didn't return a file on disk.")
			continue
		}

		locals = append(locals, named.Name())
	}

	p.uploadPaths(a, c, locals, cwd)
}

func (p *Panel) downloadFile(a base.Host, c *sftpConn, src string) {
	name := transfer.SafeName(path.Base(src))
	w, err := a.Explorer().CreateFile(name)

	if err != nil {
		return
	}

	if f, ok := w.(*os.File); ok {
		f.Close()
		p.enqueue(a, c, &transfer.Job{Kind: transfer.Download, Name: name, Remote: src, Local: f.Name()}, "", nil)
		return
	}

	p.enqueue(a, c, &transfer.Job{Kind: transfer.Download, Name: name, Remote: src, Writer: w}, "", nil)
}

func (p *Panel) resumePending(a base.Host, c *sftpConn) {
	saved := a.Transfers().TakePending(c.hostID)

	if len(saved) == 0 {
		return
	}

	for _, s := range saved {
		p.enqueue(a, c, s.Job(), "", nil)
	}

	a.Toasts().Info("Resuming transfers", fmt.Sprintf("%d interrupted transfers continue where they stopped.", len(saved)))
}

func (p *Panel) saveToDownloads(a base.Host, c *sftpConn, name, src string) {
	home, err := os.UserHomeDir()

	if err != nil {
		a.Toasts().Error("Couldn't download", err.Error())
		return
	}

	name = transfer.SafeName(name)
	dst := unique(filepath.Join(home, "Downloads", name))

	p.enqueue(a, c, &transfer.Job{Kind: transfer.Download, Name: name, Remote: src, Local: dst}, "", func(j *transfer.Job) {
		done, _ := j.Progress()
		a.Toasts().SuccessAction("Downloaded "+name, size(done, j.Files())+" · saved in Downloads", "Open folder", func() { open.File(folderOf(dst)) })
	})
}

func unique(p string) string {
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}

	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)

	for i := 2; ; i++ {
		c := fmt.Sprintf("%s (%d)%s", base, i, ext)

		if _, err := os.Stat(c); os.IsNotExist(err) {
			return c
		}
	}
}

func (p *Panel) jobRow(a base.Host, gtx C, j *transfer.Job, r *jobRow, mixed bool) D {
	k := a.Kit()
	th := k.Th
	done, total := j.Progress()
	state := j.State()

	if !j.Finished() {
		r.watched = true
	}

	if j.Finished() && r.finished.IsZero() && r.watched {
		r.finished = gtx.Now
	}

	if r.reveal.Clicked(gtx) {
		open.File(folderOf(j.Local))
	}

	fraction := float32(0)

	if total > 0 {
		fraction = float32(done) / float32(total)
	}

	row := effect.Row{Style: rowStyle(a.Settings().UploadEffect), Name: j.Name, Size: total, Shown: r.filled.Animate(gtx, fraction, flightFill)}
	row.Waiting, row.Done = state == transfer.Queued, j.Finished()

	hovered := r.hover.Update(gtx.Source)

	button := func(gtx C, clk *widget.Clickable, icon *icons.Icon, label string) D {
		gtx.Constraints.Min = image.Point{}
		return tipped(k, gtx, clk, label, "", kit.TipAbove, func(C) D { return k.IconButtonSized(gtx, clk, icon, false, 22, 14, th.TextMuted) })
	}

	small := func(gtx C, c color.NRGBA, s string) D {
		return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: c, MaxLines: 2}, s)
	}

	trailing := func(gtx C) D {
		gtx.Constraints.Min = image.Point{}

		switch {
		case hovered && !j.Finished():
			return button(gtx, &r.cancel, icons.Close, "Cancel")
		case state == transfer.Failed && retryable(j):
			return quietButton(k, gtx, &r.retry, "Retry")
		case hovered && state == transfer.Done && j.Kind == transfer.Download && j.Local != "" && !j.Transient:
			return button(gtx, &r.reveal, icons.FolderOpen, "Open folder")
		case state == transfer.Done:
			return small(gtx, th.TextMuted, format.Size(done))
		case state == transfer.Cancelled:
			return small(gtx, th.TextFaint, "Cancelled")
		case state == transfer.Failed:
			return D{}
		}

		return row.Detail(k, gtx)
	}

	grown := r.appear.Animate(gtx, 1, kit.Slow)
	rec := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 4, Right: 4}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(jobHeight)

		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return jobIcon(gtx, th, j, r, row, mixed) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.Y = 0

				if state != transfer.Failed {
					return row.Label(k, gtx)
				}

				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(kit.Gap(5)),
					layout.Rigid(func(gtx C) D { return row.Label(k, gtx) }),
					layout.Rigid(func(gtx C) D { return small(gtx, th.Danger, j.Err().Error()) }),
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
	r.hover.Add(gtx.Ops)
	lit := k.Hover(gtx, kit.Key(r, 1), hovered)
	kit.RRect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(th.RadiusSmall), kit.Fade(th.Hover, lit))
	call.Add(gtx.Ops)
	return dims
}

func retryable(j *transfer.Job) bool {
	return j.Local != "" && !j.Transient
}

func (p *Panel) sendAgain(a base.Host, j *transfer.Job) {
	c := p.connFrom(j.HostID)

	if c == nil {
		a.Toasts().Error("Couldn't retry "+j.Name, "Open SFTP on its host first.")
		return
	}

	reload := ""

	if j.Kind == transfer.Upload {
		reload = path.Dir(j.Remote)
	}

	p.enqueue(a, c, again(j), reload, nil)
}

func rowStyle(chosen string) string {
	switch chosen {
	case config.UploadBlocks, config.UploadLine:
		return config.UploadGlow
	}

	return chosen
}

func jobIcon(gtx C, th *theme.Theme, j *transfer.Job, r *jobRow, row effect.Row, mixed bool) D {
	switch j.State() {
	case transfer.Failed:
		return icons.Error.Layout(gtx, 16, th.Danger)
	case transfer.Cancelled:
		return icons.Close.Layout(gtx, 16, th.TextFaint)
	case transfer.Done:
		return poppedCheck(gtx, 16, th.Success, gtx.Now.Sub(r.finished))
	}

	if mixed {
		return row.Icon(gtx, th, directionIcon(j.Kind), th.TextMuted)
	}

	icon, tint := entryStyle(th, sshx.Entry{Name: j.Name, IsDir: j.Files() > 1})
	return row.Icon(gtx, th, icon, tint)
}

func (p *Panel) pendingRow(a base.Host, gtx C, s transfer.Saved, dismiss *widget.Clickable) D {
	k := a.Kit()
	th := k.Th
	host := "its host"

	if h, ok := a.Vault().Host(s.HostID); ok {
		host = h.Title()
	}

	return layout.Inset{Left: 4, Right: 4, Bottom: 8}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return directionIcon(s.Kind).Layout(gtx, 16, th.TextFaint) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, s.Name) }),
					layout.Rigid(kit.Gap(4)),
					layout.Rigid(func(gtx C) D {
						return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextMuted, MaxLines: 2}, "Interrupted · resumes when you open SFTP on "+host)
					}),
				)
			}),
			layout.Rigid(func(gtx C) D { return k.IconButtonSized(gtx, dismiss, icons.Close, false, 24, 14, th.TextMuted) }),
		)
	})
}

func (p *Panel) downloadEntries(a base.Host, c *sftpConn, cwd string, picked []sshx.Entry) {
	if len(picked) == 1 && !picked[0].Folder() {
		go p.downloadFile(a, c, path.Join(cwd, picked[0].Name))
		return
	}

	go func() {
		for _, e := range picked {
			full := path.Join(cwd, e.Name)

			if e.LinkDir {
				real, err := c.sftp().RealPath(full)

				if err != nil {
					a.Toasts().Error("Couldn't download "+e.Name, err.Error())
					continue
				}

				full = real
			}

			p.saveToDownloads(a, c, e.Name, full)
		}
	}()
}

func (p *Panel) Ready(sessID string) bool {
	c := p.connFor(sessID)

	if c == nil {
		return false
	}

	cwd, _, loading, _ := c.snapshot()
	return c.sftp() != nil && cwd != "" && !loading
}
