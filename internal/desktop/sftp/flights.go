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

func (flights *flights) sync(now time.Time, jobs []*transfer.Job) {
	if flights.byID == nil {
		flights.byID = map[int]*flight{}
	}

	stale := now.Sub(flights.synced) > flightStale
	flights.synced = now
	live := map[int]struct{}{}

	for _, job := range jobs {
		live[job.ID] = struct{}{}
		_, known := flights.byID[job.ID]
		missed := job.Finished() && (stale || job.ID <= flights.newest)
		flights.newest = max(flights.newest, job.ID)

		if known || missed || job.Kind != transfer.Upload {
			continue
		}

		flights.byID[job.ID] = takeOff(now, job)
	}

	for id, one := range flights.byID {
		if _, ok := live[id]; !ok || one.over(now) {
			delete(flights.byID, id)
		}
	}
}

func takeOff(now time.Time, job *transfer.Job) *flight {
	out := &flight{job: job, dir: path.Dir(job.Remote), entry: sshx.Entry{Name: path.Base(job.Remote), ModTime: now}}

	if info, err := os.Stat(job.Local); err == nil {
		out.entry.IsDir = info.IsDir()

		if !info.IsDir() {
			out.entry.Size = info.Size()
		}
	}

	out.filled.Set(0)
	out.appear.Set(0)
	return out
}

func (flight *flight) over(now time.Time) bool {
	switch flight.job.State() {
	case transfer.Failed, transfer.Cancelled:
		return true
	}

	return !flight.landed.IsZero() && now.Sub(flight.landed) > flightWait
}

func (flight *flight) progress(gtx Context) float32 {
	target := float32(0)

	if done, total := flight.job.Progress(); total > 0 {
		target = min(float32(done)/float32(total), almostDone)
	}

	if flight.job.State() == transfer.Done {
		target = 1
	}

	shown := flight.filled.Animate(gtx, target, flightFill)

	if shown >= 1 && flight.landed.IsZero() {
		flight.landed = gtx.Now
	}

	return shown
}

func (flight *flight) showing(now time.Time) bool {
	return flight.landed.IsZero() || now.Sub(flight.landed) < effect.Linger
}

func (flight *flight) row(gtx Context, style string, entry sshx.Entry) effect.Row {
	shown := flight.progress(gtx)
	out := effect.Row{Style: style, Name: entry.Name, Weight: nameWeight(entry), Size: flight.entry.Size, Shown: shown}
	out.Waiting = flight.job.State() == transfer.Queued

	if _, total := flight.job.Progress(); total > 0 {
		out.Size = total
	}

	if !flight.landed.IsZero() {
		out.Done, out.Since = true, gtx.Now.Sub(flight.landed)
	}

	return out
}

func (flights *flights) to(hostID, dir string) map[string]*flight {
	out := map[string]*flight{}

	for _, one := range flights.byID {
		if one.job.HostID != hostID || one.dir != dir {
			continue
		}

		if other := out[one.entry.Name]; other == nil || other.job.ID < one.job.ID {
			out[one.entry.Name] = one
		}
	}

	return out
}

func (ghostList *ghostList) with(entries []sshx.Entry, flying map[string]*flight) ([]sshx.Entry, map[string]struct{}) {
	if len(flying) == 0 {
		return entries, nil
	}

	missing := map[string]struct{}{}

	for name := range flying {
		missing[name] = struct{}{}
	}

	for _, entry := range entries {
		delete(missing, entry.Name)
	}

	if len(missing) == 0 {
		return entries, nil
	}

	var key strings.Builder
	var added []sshx.Entry

	for _, entry := range sortedGhosts(flying, missing) {
		added = append(added, entry)
		key.WriteString(entry.Name + "/" + strconv.FormatInt(entry.Size, 10) + "/")
	}

	same := len(entries) == len(ghostList.source) && (len(entries) == 0 || &entries[0] == &ghostList.source[0])

	if !same || key.String() != ghostList.key {
		ghostList.source, ghostList.key = entries, key.String()
		ghostList.out = append(append([]sshx.Entry{}, entries...), added...)
	}

	return ghostList.out, missing
}

func sortedGhosts(flying map[string]*flight, missing map[string]struct{}) []sshx.Entry {
	all := make([]sshx.Entry, 0, len(missing))

	for name := range missing {
		all = append(all, flying[name].entry)
	}

	return arrange(all, viewOptions{hidden: true})
}
