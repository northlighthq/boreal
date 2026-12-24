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

func (t *tray) count(jobs []*transfer.Job, waiting int) tally {
	out := tally{waiting: waiting}
	last := latest(jobs)

	for _, j := range jobs {
		done, total := j.Progress()

		if j.ID > t.idle {
			out.done += done
			out.total += total
		}

		switch j.State() {
		case transfer.Failed:
			if last[target(j)] == j.ID {
				out.failed++
			}
		case transfer.Done:
			out.finished++
			out.uploaded += uploads(j)
		case transfer.Cancelled:
			out.cancelled++
		case transfer.Queued:
			out.queued++
			out.active++
			out.uploading += uploads(j)
		case transfer.Running:
			out.active++
			out.uploading += uploads(j)
			out.name, out.kind = j.Name, j.Kind
		}
	}

	batch := 0

	for _, j := range jobs {
		if j.ID <= t.idle {
			continue
		}

		batch++

		if j.Finished() {
			out.progress++
			continue
		}

		if done, total := j.Progress(); total > 0 {
			out.progress += float32(done) / float32(total)
		}
	}

	if batch > 0 {
		out.progress /= float32(batch)
	}

	if out.active == 0 && len(jobs) > 0 {
		t.idle = jobs[len(jobs)-1].ID
	}

	return out
}

func target(j *transfer.Job) string {
	return j.HostID + "\x00" + j.Local + "\x00" + j.Remote
}

func latest(jobs []*transfer.Job) map[string]int {
	out := map[string]int{}

	for _, j := range jobs {
		out[target(j)] = j.ID
	}

	return out
}

func uploads(j *transfer.Job) int {
	if j.Kind == transfer.Upload {
		return 1
	}

	return 0
}

func (t tally) headline() string {
	switch {
	case t.active == 1 && t.name != "":
		return direction(t.uploading, 1, "Uploading ", "Downloading ", "") + t.name
	case t.active > 0:
		return direction(t.uploading, t.active, "Uploading ", "Downloading ", "Transferring ") + plural(t.active, "file")
	case t.failed > 0 && t.finished > 0:
		return fmt.Sprintf("%d failed · %d done", t.failed, t.finished)
	case t.failed > 0:
		return fmt.Sprintf("%d failed", t.failed)
	case t.waiting > 0:
		return plural(t.waiting, "file") + " waiting to finish"
	case t.finished == 0 && t.cancelled > 0:
		return plural(t.cancelled, "file") + " cancelled"
	}

	return plural(t.finished, "file") + direction(t.uploaded, t.finished, " uploaded", " downloaded", " transferred")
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

func (t tally) settled() bool {
	return t.active+t.failed+t.waiting == 0
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}

	return fmt.Sprintf("%d %ss", n, what)
}

func (p *Panel) status(a base.Host, gtx C, summary layout.Widget, picking bool) D {
	q := a.Transfers()
	jobs, pending, unsaved := q.Jobs(), q.Pending(), p.unsaved()
	tray := &p.tray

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

	if p.clear.Clicked(gtx) {
		tray.open, tray.leaving = false, true
	}

	if tray.expired(gtx, counts) {
		tray.leaving = true
	}

	if counts.active > 0 {
		tray.leaving = false
	}

	if tray.leaving && counts.waiting > 0 {
		q.ClearFinished()
		tray.leaving = false
	}

	shown := tray.shown.Animate(gtx, kit.B2F(!tray.leaving), kit.Slow)
	grown := tray.grow.Animate(gtx, kit.B2F(tray.open), kit.Slow)

	if tray.leaving && shown == 0 {
		q.ClearFinished()
		gtx.Execute(op.InvalidateCmd{})
	}

	line := func(gtx C) D { return p.transferLine(a, gtx, counts) }

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if picking {
				return summary(gtx)
			}

			return swap(gtx, shown, summary, line)
		}),
		layout.Rigid(func(gtx C) D {
			if !picking {
				return D{}
			}

			return reveal(gtx, shown, line)
		}),
		layout.Rigid(func(gtx C) D {
			if grown == 0 {
				return D{}
			}

			gtx.Constraints.Max.Y /= openShare
			rows := p.trayRows(a, gtx, counts, jobs, pending, unsaved)

			for i, row := range rows {
				rows[i] = func(gtx C) D { return cascade(gtx, grown, i, len(rows), row) }
			}

			return reveal(gtx, grown, func(gtx C) D { return p.openRows(a.Kit(), gtx, counts, rows) })
		}),
	)
}

func (p *Panel) openRows(k *kit.Kit, gtx C, t tally, rows []layout.Widget) D {
	return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx C) D {
		macro := op.Record(gtx.Ops)
		dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				return k.List(gtx, &p.tray.list, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
			}),
			layout.Rigid(func(gtx C) D { return p.trayFoot(k, gtx, t) }),
		)
		call := macro.Stop()
		at := gtx.Dp(guideLeft)
		kit.Rect(gtx, image.Rect(at, 0, at+gtx.Dp(1), dims.Size.Y), k.Th.FieldLine)
		call.Add(gtx.Ops)
		return dims
	})
}

func (p *Panel) trayFoot(k *kit.Kit, gtx C, t tally) D {
	label, clk := "", &p.tray.cancelAll

	switch {
	case t.active > 1:
		label = "Cancel all"
	case t.active == 0 && t.failed > 1:
		label, clk = "Retry all", &p.tray.retryAll
	}

	if t.active == 0 && label == "" {
		return D{}
	}

	return layout.Inset{Left: rowsLeft + 4, Right: 12}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(footHeight)

		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				return k.Label(gtx, kit.TextStyle{Size: k.Th.TextSizeSmall, Color: k.Th.TextFaint, MaxLines: 1}, p.tray.rate)
			}),
			layout.Rigid(func(gtx C) D {
				if label == "" {
					return D{}
				}

				return quietButton(k, gtx, clk, label)
			}),
		)
	})
}

func quietButton(k *kit.Kit, gtx C, clk *widget.Clickable, label string) D {
	return clk.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		tint := kit.Lerp(k.Th.TextMuted, k.Th.Text, k.Hover(gtx, kit.Key(clk, 1), clk.Hovered()))
		dims := layout.Inset{Left: 8, Top: 5, Bottom: 5}.Layout(gtx, func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Size: k.Th.TextSizeSmall, Weight: font.Medium, Color: tint, MaxLines: 1}, label)
		})
		kit.Cursor(gtx, dims.Size, pointer.CursorPointer)
		return dims
	})
}

func cascade(gtx C, grown float32, i, n int, w layout.Widget) D {
	shown := min(max(grown*(1+cascadeLag)-cascadeLag*float32(i)/float32(max(n, 1)), 0), 1)

	if shown == 1 {
		return w(gtx)
	}

	defer op.Offset(image.Pt(0, -int(float32(gtx.Dp(lineSlide))*(1-shown)))).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	return w(gtx)
}

func swap(gtx C, shown float32, from, to layout.Widget) D {
	slide := float32(gtx.Dp(lineSlide))
	var dims D

	draw := func(w layout.Widget, alpha, offset float32) {
		if alpha <= 0 {
			return
		}

		defer op.Offset(image.Pt(0, int(offset))).Push(gtx.Ops).Pop()
		defer paint.PushOpacity(gtx.Ops, alpha).Pop()
		dims = w(gtx)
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

func reveal(gtx C, shown float32, w layout.Widget) D {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	dims.Size.Y = int(float32(dims.Size.Y) * shown)
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	call.Add(gtx.Ops)
	return dims
}

func (t *tray) follow(gtx C, counts tally) {
	busy := counts.active > 0

	if busy && !t.busy {
		t.filled.Set(0)
	}

	if !busy && (t.busy || t.landed.IsZero()) {
		t.landed = gtx.Now
	}

	t.busy = busy
}

func (t *tray) expired(gtx C, counts tally) bool {
	if !counts.settled() || t.open || t.leaving {
		return false
	}

	if t.toggle.Hovered() {
		t.landed = gtx.Now.Add(-doneLinger / 2)
		return false
	}

	end := t.landed.Add(doneLinger)

	if gtx.Now.Before(end) {
		gtx.Execute(op.InvalidateCmd{At: end})
		return false
	}

	return true
}

func chevron(gtx C, open float32, tint color.NRGBA) D {
	half := float32(gtx.Dp(14)) / 2
	defer op.Affine(f32.Affine2D{}.Rotate(f32.Pt(half, half), open*math.Pi)).Push(gtx.Ops).Pop()
	return icons.ExpandMore.Layout(gtx, 14, tint)
}

func (p *Panel) transferLine(a base.Host, gtx C, t tally) D {
	k := a.Kit()
	th := k.Th
	tray := &p.tray
	row := effect.Row{Style: rowStyle(a.Settings().UploadEffect), Name: t.headline(), Done: t.active == 0}
	aside := ""
	tray.rate = ""

	if t.active > 0 {
		known := t.total

		if t.queued > 0 {
			known = t.done
		}

		row.Shown = tray.filled.Animate(gtx, t.progress, flightFill)
		rate, left := tray.speed.parts(gtx.Now, t.done, known)
		aside, tray.rate = fmt.Sprintf("%d%%", int(row.Shown*100)), rate

		if left != "" {
			aside += " · " + left + " left"
		}
	}

	speed := tray.rate

	if tray.open {
		speed = ""
	}

	failed := t.active == 0 && t.failed > 0

	headline := func(gtx C) D {
		if failed {
			return k.Label(gtx, kit.TextStyle{Color: th.Danger, MaxLines: 1}, row.Name)
		}

		return row.Label(k, gtx)
	}

	line := func(gtx C) D {
		return tray.toggle.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(statusHeight))
			kit.Cursor(gtx, gtx.Constraints.Min, pointer.CursorPointer)

			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, headline),
				layout.Rigid(kit.Gap(8)),
				layout.Rigid(func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 1}, aside)
				}),
				layout.Rigid(kit.Gap(6)),
				layout.Rigid(func(gtx C) D { return chevron(gtx, tray.grow.Animate(gtx, kit.B2F(tray.open), kit.Slow), th.TextFaint) }),
			)
		})
	}

	return layout.Inset{Left: 14, Right: 12, Bottom: 2}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return tipped(k, gtx, &tray.toggle, speed, "", kit.TipBelowStart, line) }),
			layout.Rigid(func(gtx C) D {
				if !failed {
					return D{}
				}

				gtx.Constraints.Min = image.Point{}

				return tipped(k, gtx, &p.clear, "Clear", "", kit.TipBelowEnd, func(gtx C) D {
					return k.IconButtonSized(gtx, &p.clear, icons.Close, false, 24, 14, th.TextMuted)
				})
			}),
		)
	})
}

func (p *Panel) trayRows(a base.Host, gtx C, t tally, jobs []*transfer.Job, pending []transfer.Saved, unsaved []edits.Draft) []layout.Widget {
	q := a.Transfers()
	var rows []layout.Widget

	if p.jobRows == nil {
		p.jobRows = map[int]*jobRow{}
	}

	for _, d := range unsaved {
		rows = append(rows, func(gtx C) D { return p.draftRow(a, gtx, d) })
	}

	if len(p.dismiss) < len(pending) {
		p.dismiss = make([]widget.Clickable, len(pending))
	}

	for i, s := range pending {
		if p.dismiss[i].Clicked(gtx) {
			q.Dismiss(s)
			continue
		}

		rows = append(rows, func(gtx C) D { return p.pendingRow(a, gtx, s, &p.dismiss[i]) })
	}

	last := latest(jobs)
	mixed := t.uploading+t.uploaded > 0 && t.uploading+t.uploaded < t.active+t.finished
	cancelAll, retryAll := p.tray.cancelAll.Clicked(gtx), p.tray.retryAll.Clicked(gtx)

	for _, j := range failedFirst(jobs) {
		failed := j.State() == transfer.Failed

		if failed && last[target(j)] != j.ID {
			continue
		}

		r := p.jobRows[j.ID]

		if r == nil {
			r = &jobRow{}
			r.appear.Set(kit.B2F(p.tray.grow.Running(gtx.Now)))
			p.jobRows[j.ID] = r
		}

		if r.cancel.Clicked(gtx) || cancelAll {
			q.Cancel(j.ID)
		}

		if r.retry.Clicked(gtx) || retryAll && failed && retryable(j) {
			p.sendAgain(a, j)
		}

		rows = append(rows, func(gtx C) D { return p.jobRow(a, gtx, j, r, mixed) })
	}

	for i, row := range rows {
		rows[i] = func(gtx C) D { return layout.Inset{Left: rowsLeft, Right: 8}.Layout(gtx, row) }
	}

	return rows
}

func failedFirst(jobs []*transfer.Job) []*transfer.Job {
	out := make([]*transfer.Job, 0, len(jobs))
	var rest []*transfer.Job

	for _, j := range jobs {
		if j.State() == transfer.Failed {
			out = append(out, j)
			continue
		}

		rest = append(rest, j)
	}

	return append(out, rest...)
}

func tipped(k *kit.Kit, gtx C, clk *widget.Clickable, label, shortcut string, place kit.TipPlacement, w layout.Widget) D {
	dims := w(gtx)

	if label != "" && clk.Hovered() {
		k.Tooltip(gtx, dims.Size, label, shortcut, place)
	}

	return dims
}
