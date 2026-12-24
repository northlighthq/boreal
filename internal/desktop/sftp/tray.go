package sftp

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/effect"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/edits"
	"github.com/northlighthq/windgate/internal/core/transfer"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	doneLinger = 3 * time.Second
	lineSlide  = unit.Dp(10)
	openShare  = 2
	guideLeft  = unit.Dp(16)
	rowsLeft   = unit.Dp(24)
	footHeight = unit.Dp(26)
	cascadeLag = 0.7
)

type tray struct {
	open                bool
	leaving             bool
	busy                bool
	idle                int
	landed              time.Time
	speed               meter
	shown               kit.Anim
	grow                kit.Anim
	filled              kit.Anim
	rate                string
	toggle              widget.Clickable
	cancelAll, retryAll widget.Clickable
	list                kit.ScrollList
}

type tally struct {
	uploading, uploaded                                  int
	active, queued, finished, failed, waiting, cancelled int
	name                                                 string
	kind                                                 transfer.Kind
	done, total                                          int64
	progress                                             float32
}

func (tray *tray) count(jobs []*transfer.Job, waiting int) tally {
	out := tally{waiting: waiting}
	last := latest(jobs)

	for _, job := range jobs {
		done, total := job.Progress()

		if job.ID > tray.idle {
			out.done += done
			out.total += total
		}

		switch job.State() {
		case transfer.Failed:
			if last[target(job)] == job.ID {
				out.failed++
			}
		case transfer.Done:
			out.finished++
			out.uploaded += uploads(job)
		case transfer.Cancelled:
			out.cancelled++
		case transfer.Queued:
			out.queued++
			out.active++
			out.uploading += uploads(job)
		case transfer.Running:
			out.active++
			out.uploading += uploads(job)
			out.name, out.kind = job.Name, job.Kind
		}
	}

	batch := 0

	for _, job := range jobs {
		if job.ID <= tray.idle {
			continue
		}

		batch++

		if job.Finished() {
			out.progress++
			continue
		}

		if done, total := job.Progress(); total > 0 {
			out.progress += float32(done) / float32(total)
		}
	}

	if batch > 0 {
		out.progress /= float32(batch)
	}

	if out.active == 0 && len(jobs) > 0 {
		tray.idle = jobs[len(jobs)-1].ID
	}

	return out
}

func target(job *transfer.Job) string {
	return job.HostID + "\x00" + job.Local + "\x00" + job.Remote
}

func latest(jobs []*transfer.Job) map[string]int {
	out := map[string]int{}

	for _, job := range jobs {
		out[target(job)] = job.ID
	}

	return out
}

func uploads(job *transfer.Job) int {
	if job.Kind == transfer.Upload {
		return 1
	}

	return 0
}

func (tally tally) headline() string {
	switch {
	case tally.active == 1 && tally.name != "":
		return direction(tally.uploading, 1, "Uploading ", "Downloading ", "") + tally.name
	case tally.active > 0:
		return direction(tally.uploading, tally.active, "Uploading ", "Downloading ", "Transferring ") + plural(tally.active, "file")
	case tally.failed > 0 && tally.finished > 0:
		return fmt.Sprintf("%d failed · %d done", tally.failed, tally.finished)
	case tally.failed > 0:
		return fmt.Sprintf("%d failed", tally.failed)
	case tally.waiting > 0:
		return plural(tally.waiting, "file") + " waiting to finish"
	case tally.finished == 0 && tally.cancelled > 0:
		return plural(tally.cancelled, "file") + " cancelled"
	}

	return plural(tally.finished, "file") + direction(tally.uploaded, tally.finished, " uploaded", " downloaded", " transferred")
}

func direction(uploads, all int, up, down, both string) string {
	switch uploads {
	case all:
		return up
	case 0:
		return down
	}

	return both
}

func (tally tally) settled() bool {
	return tally.active+tally.failed+tally.waiting == 0
}

func plural(count int, what string) string {
	if count == 1 {
		return "1 " + what
	}

	return fmt.Sprintf("%d %ss", count, what)
}

func (panel *Panel) status(app base.Host, gtx Context, summary layout.Widget, picking bool) Dimensions {
	queue := app.Transfers()
	jobs, pending, unsaved := queue.Jobs(), queue.Pending(), panel.unsaved()
	tray := &panel.tray

	if len(jobs)+len(pending)+len(unsaved) == 0 {
		tray.open, tray.leaving, tray.busy = false, false, false
		tray.landed = time.Time{}
		tray.shown.Set(0)
		tray.grow.Set(0)
		return summary(gtx)
	}

	counts := tray.count(jobs, len(pending)+len(unsaved))
	tray.follow(gtx, counts)

	if tray.toggle.Clicked(gtx) {
		tray.open = !tray.open
	}

	if panel.clear.Clicked(gtx) {
		tray.open, tray.leaving = false, true
	}

	if tray.expired(gtx, counts) {
		tray.leaving = true
	}

	if counts.active > 0 {
		tray.leaving = false
	}

	if tray.leaving && counts.waiting > 0 {
		queue.ClearFinished()
		tray.leaving = false
	}

	shown := tray.shown.Animate(gtx, kit.B2F(!tray.leaving), kit.Slow)
	grown := tray.grow.Animate(gtx, kit.B2F(tray.open), kit.Slow)

	if tray.leaving && shown == 0 {
		queue.ClearFinished()
		gtx.Execute(op.InvalidateCmd{})
	}

	line := func(gtx Context) Dimensions { return panel.transferLine(app, gtx, counts) }

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions {
			if picking {
				return summary(gtx)
			}

			return swap(gtx, shown, summary, line)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if !picking {
				return Dimensions{}
			}

			return reveal(gtx, shown, line)
		}),
		layout.Rigid(func(gtx Context) Dimensions {
			if grown == 0 {
				return Dimensions{}
			}

			gtx.Constraints.Max.Y /= openShare
			rows := panel.trayRows(app, gtx, counts, jobs, pending, unsaved)

			for index, row := range rows {
				rows[index] = func(gtx Context) Dimensions { return cascade(gtx, grown, index, len(rows), row) }
			}

			return reveal(gtx, grown, func(gtx Context) Dimensions { return panel.openRows(app.Kit(), gtx, counts, rows) })
		}),
	)
}

func (panel *Panel) openRows(ui *kit.Kit, gtx Context, tally tally, rows []layout.Widget) Dimensions {
	return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
		macro := op.Record(gtx.Ops)
		dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = 0
				return ui.List(gtx, &panel.tray.list, len(rows), func(gtx Context, index int) Dimensions { return rows[index](gtx) })
			}),
			layout.Rigid(func(gtx Context) Dimensions { return panel.trayFoot(ui, gtx, tally) }),
		)
		call := macro.Stop()
		at := gtx.Dp(guideLeft)
		kit.Rect(gtx, image.Rect(at, 0, at+gtx.Dp(1), dims.Size.Y), ui.Th.FieldLine)
		call.Add(gtx.Ops)
		return dims
	})
}

func (panel *Panel) trayFoot(ui *kit.Kit, gtx Context, tally tally) Dimensions {
	label, clk := "", &panel.tray.cancelAll

	switch {
	case tally.active > 1:
		label = "Cancel all"
	case tally.active == 0 && tally.failed > 1:
		label, clk = "Retry all", &panel.tray.retryAll
	}

	if tally.active == 0 && label == "" {
		return Dimensions{}
	}

	return layout.Inset{Left: rowsLeft + 4, Right: 12}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(footHeight)

		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = 0
				return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Color: ui.Th.TextFaint, MaxLines: 1}, panel.tray.rate)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if label == "" {
					return Dimensions{}
				}

				return quietButton(ui, gtx, clk, label)
			}),
		)
	})
}

func quietButton(ui *kit.Kit, gtx Context, clk *widget.Clickable, label string) Dimensions {
	return clk.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min = image.Point{}
		tint := kit.Lerp(ui.Th.TextMuted, ui.Th.Text, ui.Hover(gtx, kit.Key(clk, 1), clk.Hovered()))
		dims := layout.Inset{Left: 8, Top: 5, Bottom: 5}.Layout(gtx, func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Size: ui.Th.TextSizeSmall, Weight: font.Medium, Color: tint, MaxLines: 1}, label)
		})
		kit.Cursor(gtx, dims.Size, pointer.CursorPointer)
		return dims
	})
}

func cascade(gtx Context, grown float32, index, count int, content layout.Widget) Dimensions {
	shown := min(max(grown*(1+cascadeLag)-cascadeLag*float32(index)/float32(max(count, 1)), 0), 1)

	if shown == 1 {
		return content(gtx)
	}

	defer op.Offset(image.Pt(0, -int(float32(gtx.Dp(lineSlide))*(1-shown)))).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	return content(gtx)
}

func swap(gtx Context, shown float32, from, to layout.Widget) Dimensions {
	slide := float32(gtx.Dp(lineSlide))
	var dims Dimensions

	draw := func(content layout.Widget, alpha, offset float32) {
		if alpha <= 0 {
			return
		}

		defer op.Offset(image.Pt(0, int(offset))).Push(gtx.Ops).Pop()
		defer paint.PushOpacity(gtx.Ops, alpha).Pop()
		dims = content(gtx)
	}

	draw(from, 1-shown*2, -slide*shown)
	draw(to, shown*2-1, slide*(1-shown))

	if dims.Size.Y == 0 {
		macro := op.Record(gtx.Ops)
		dims = from(gtx)
		macro.Stop()
	}

	return dims
}

func reveal(gtx Context, shown float32, content layout.Widget) Dimensions {
	macro := op.Record(gtx.Ops)
	dims := content(gtx)
	call := macro.Stop()
	dims.Size.Y = int(float32(dims.Size.Y) * shown)
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	call.Add(gtx.Ops)
	return dims
}

func (tray *tray) follow(gtx Context, counts tally) {
	busy := counts.active > 0

	if busy && !tray.busy {
		tray.filled.Set(0)
	}

	if !busy && (tray.busy || tray.landed.IsZero()) {
		tray.landed = gtx.Now
	}

	tray.busy = busy
}

func (tray *tray) expired(gtx Context, counts tally) bool {
	if !counts.settled() || tray.open || tray.leaving {
		return false
	}

	if tray.toggle.Hovered() {
		tray.landed = gtx.Now.Add(-doneLinger / 2)
		return false
	}

	end := tray.landed.Add(doneLinger)

	if gtx.Now.Before(end) {
		gtx.Execute(op.InvalidateCmd{At: end})
		return false
	}

	return true
}

func chevron(gtx Context, open float32, tint color.NRGBA) Dimensions {
	half := float32(gtx.Dp(14)) / 2
	defer op.Affine(f32.Affine2D{}.Rotate(f32.Pt(half, half), open*math.Pi)).Push(gtx.Ops).Pop()
	return icons.ExpandMore.Layout(gtx, 14, tint)
}

func (panel *Panel) transferLine(app base.Host, gtx Context, tally tally) Dimensions {
	ui := app.Kit()
	th := ui.Th
	tray := &panel.tray
	row := effect.Row{Style: rowStyle(app.Settings().UploadEffect), Name: tally.headline(), Done: tally.active == 0}
	aside := ""
	tray.rate = ""

	if tally.active > 0 {
		known := tally.total

		if tally.queued > 0 {
			known = tally.done
		}

		row.Shown = tray.filled.Animate(gtx, tally.progress, flightFill)
		rate, left := tray.speed.parts(gtx.Now, tally.done, known)
		aside, tray.rate = fmt.Sprintf("%d%%", int(row.Shown*100)), rate

		if left != "" {
			aside += " · " + left + " left"
		}
	}

	speed := tray.rate

	if tray.open {
		speed = ""
	}

	failed := tally.active == 0 && tally.failed > 0

	headline := func(gtx Context) Dimensions {
		if failed {
			return ui.Label(gtx, kit.TextStyle{Color: th.Danger, MaxLines: 1}, row.Name)
		}

		return row.Label(ui, gtx)
	}

	line := func(gtx Context) Dimensions {
		return tray.toggle.Layout(gtx, func(gtx Context) Dimensions {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(statusHeight))
			kit.Cursor(gtx, gtx.Constraints.Min, pointer.CursorPointer)

			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, headline),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 1}, aside)
				}),
				layout.Rigid(kit.Gap(6)),
				layout.Rigid(func(gtx Context) Dimensions {
					return chevron(gtx, tray.grow.Animate(gtx, kit.B2F(tray.open), kit.Slow), th.TextFaint)
				}),
			)
		})
	}

	return layout.Inset{Left: 14, Right: 12, Bottom: 2}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions { return tipped(ui, gtx, &tray.toggle, speed, "", kit.TipBelowStart, line) }),
			layout.Rigid(func(gtx Context) Dimensions {
				if !failed {
					return Dimensions{}
				}

				gtx.Constraints.Min = image.Point{}

				return tipped(ui, gtx, &panel.clear, "Clear", "", kit.TipBelowEnd, func(gtx Context) Dimensions {
					return ui.IconButtonSized(gtx, &panel.clear, icons.Close, false, 24, 14, th.TextMuted)
				})
			}),
		)
	})
}

func (panel *Panel) trayRows(app base.Host, gtx Context, tally tally, jobs []*transfer.Job, pending []transfer.Saved, unsaved []edits.Draft) []layout.Widget {
	queue := app.Transfers()
	var rows []layout.Widget

	if panel.jobRows == nil {
		panel.jobRows = map[int]*jobRow{}
	}

	for _, draft := range unsaved {
		rows = append(rows, func(gtx Context) Dimensions { return panel.draftRow(app, gtx, draft) })
	}

	if len(panel.dismiss) < len(pending) {
		panel.dismiss = make([]widget.Clickable, len(pending))
	}

	for index, saved := range pending {
		if panel.dismiss[index].Clicked(gtx) {
			queue.Dismiss(saved)
			continue
		}

		rows = append(rows, func(gtx Context) Dimensions { return panel.pendingRow(app, gtx, saved, &panel.dismiss[index]) })
	}

	last := latest(jobs)
	mixed := tally.uploading+tally.uploaded > 0 && tally.uploading+tally.uploaded < tally.active+tally.finished
	cancelAll, retryAll := panel.tray.cancelAll.Clicked(gtx), panel.tray.retryAll.Clicked(gtx)

	for _, job := range failedFirst(jobs) {
		failed := job.State() == transfer.Failed

		if failed && last[target(job)] != job.ID {
			continue
		}

		row := panel.jobRows[job.ID]

		if row == nil {
			row = &jobRow{}
			row.appear.Set(kit.B2F(panel.tray.grow.Running(gtx.Now)))
			panel.jobRows[job.ID] = row
		}

		if row.cancel.Clicked(gtx) || cancelAll {
			queue.Cancel(job.ID)
		}

		if row.retry.Clicked(gtx) || retryAll && failed && retryable(job) {
			panel.sendAgain(app, job)
		}

		rows = append(rows, func(gtx Context) Dimensions { return panel.jobRow(app, gtx, job, row, mixed) })
	}

	for index, row := range rows {
		rows[index] = func(gtx Context) Dimensions { return layout.Inset{Left: rowsLeft, Right: 8}.Layout(gtx, row) }
	}

	return rows
}

func failedFirst(jobs []*transfer.Job) []*transfer.Job {
	out := make([]*transfer.Job, 0, len(jobs))
	var rest []*transfer.Job

	for _, job := range jobs {
		if job.State() == transfer.Failed {
			out = append(out, job)
			continue
		}

		rest = append(rest, job)
	}

	return append(out, rest...)
}

func tipped(ui *kit.Kit, gtx Context, clk *widget.Clickable, label, shortcut string, place kit.TipPlacement, content layout.Widget) Dimensions {
	dims := content(gtx)

	if label != "" && clk.Hovered() {
		ui.Tooltip(gtx, dims.Size, label, shortcut, place)
	}

	return dims
}
