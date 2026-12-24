package sftp

import (
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/northlighthq/windgate/internal/common/effect"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/transfer"
)

const (
	flightFill  = 450 * time.Millisecond
	flightWait  = 5 * time.Second
	flightStale = 2 * time.Second
	almostDone  = 0.99
)

type flight struct {
	job    *transfer.Job
	entry  sshx.Entry
	dir    string
	filled kit.Anim
	appear kit.Anim
	landed time.Time
}

type flights struct {
	byID   map[int]*flight
	newest int
	synced time.Time
	ghosts ghostList
}

type ghostList struct {
	source []sshx.Entry
	key    string
	out    []sshx.Entry
}

func (f *flights) sync(now time.Time, jobs []*transfer.Job) {
	if f.byID == nil {
		f.byID = map[int]*flight{}
	}

	stale := now.Sub(f.synced) > flightStale
	f.synced = now
	live := map[int]struct{}{}

	for _, j := range jobs {
		live[j.ID] = struct{}{}
		_, known := f.byID[j.ID]
		missed := j.Finished() && (stale || j.ID <= f.newest)
		f.newest = max(f.newest, j.ID)

		if known || missed || j.Kind != transfer.Upload {
			continue
		}

		f.byID[j.ID] = takeOff(now, j)
	}

	for id, one := range f.byID {
		if _, ok := live[id]; !ok || one.over(now) {
			delete(f.byID, id)
		}
	}
}

func takeOff(now time.Time, j *transfer.Job) *flight {
	out := &flight{job: j, dir: path.Dir(j.Remote), entry: sshx.Entry{Name: path.Base(j.Remote), ModTime: now}}

	if info, err := os.Stat(j.Local); err == nil {
		out.entry.IsDir = info.IsDir()

		if !info.IsDir() {
			out.entry.Size = info.Size()
		}
	}

	out.filled.Set(0)
	out.appear.Set(0)
	return out
}

func (f *flight) over(now time.Time) bool {
	switch f.job.State() {
	case transfer.Failed, transfer.Cancelled:
		return true
	}

	return !f.landed.IsZero() && now.Sub(f.landed) > flightWait
}

func (f *flight) progress(gtx C) float32 {
	target := float32(0)

	if done, total := f.job.Progress(); total > 0 {
		target = min(float32(done)/float32(total), almostDone)
	}

	if f.job.State() == transfer.Done {
		target = 1
	}

	shown := f.filled.Animate(gtx, target, flightFill)

	if shown >= 1 && f.landed.IsZero() {
		f.landed = gtx.Now
	}

	return shown
}

func (f *flight) showing(now time.Time) bool {
	return f.landed.IsZero() || now.Sub(f.landed) < effect.Linger
}

func (f *flight) row(gtx C, style string, e sshx.Entry) effect.Row {
	shown := f.progress(gtx)
	out := effect.Row{Style: style, Name: e.Name, Weight: nameWeight(e), Size: f.entry.Size, Shown: shown}
	out.Waiting = f.job.State() == transfer.Queued

	if _, total := f.job.Progress(); total > 0 {
		out.Size = total
	}

	if !f.landed.IsZero() {
		out.Done, out.Since = true, gtx.Now.Sub(f.landed)
	}

	return out
}

func (f *flights) to(hostID, dir string) map[string]*flight {
	out := map[string]*flight{}

	for _, one := range f.byID {
		if one.job.HostID != hostID || one.dir != dir {
			continue
		}

		if other := out[one.entry.Name]; other == nil || other.job.ID < one.job.ID {
			out[one.entry.Name] = one
		}
	}

	return out
}

func (g *ghostList) with(entries []sshx.Entry, flying map[string]*flight) ([]sshx.Entry, map[string]struct{}) {
	if len(flying) == 0 {
		return entries, nil
	}

	missing := map[string]struct{}{}

	for name := range flying {
		missing[name] = struct{}{}
	}

	for _, e := range entries {
		delete(missing, e.Name)
	}

	if len(missing) == 0 {
		return entries, nil
	}

	var key strings.Builder
	var added []sshx.Entry

	for _, e := range sortedGhosts(flying, missing) {
		added = append(added, e)
		key.WriteString(e.Name + "/" + strconv.FormatInt(e.Size, 10) + "/")
	}

	same := len(entries) == len(g.source) && (len(entries) == 0 || &entries[0] == &g.source[0])

	if !same || key.String() != g.key {
		g.source, g.key = entries, key.String()
		g.out = append(append([]sshx.Entry{}, entries...), added...)
	}

	return g.out, missing
}

func sortedGhosts(flying map[string]*flight, missing map[string]struct{}) []sshx.Entry {
	all := make([]sshx.Entry, 0, len(missing))

	for name := range missing {
		all = append(all, flying[name].entry)
	}

	return arrange(all, viewOptions{hidden: true})
}
