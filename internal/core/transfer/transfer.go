package transfer

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pkg/sftp"
)

type Kind int

const (
	Upload Kind = iota
	Download
)

type State int

const (
	Queued State = iota
	Running
	Done
	Failed
	Cancelled
)

const parallel = 2

var (
	ErrCancelled     = errors.New("cancelled")
	errOutsideFolder = errors.New("the server listed a file outside the folder")
)

type Job struct {
	ID        int
	Kind      Kind
	Name      string
	Local     string
	Remote    string
	HostID    string
	Resume    bool
	Replace   bool
	Transient bool
	Writer    io.WriteCloser

	client *sftp.Client
	total  atomic.Int64
	done   atomic.Int64
	files  atomic.Int64
	state  atomic.Int32
	errMu  sync.Mutex
	err    error
	closed sync.Once
	cancel context.CancelFunc
	ctx    context.Context
	onDone func(*Job)
}

func (job *Job) Progress() (done, total int64) {
	return job.done.Load(), job.total.Load()
}

func (job *Job) Files() int64 {
	return job.files.Load()
}

func (job *Job) State() State {
	return State(job.state.Load())
}

func (job *Job) Err() error {
	job.errMu.Lock()
	defer job.errMu.Unlock()
	return job.err
}

type errCloser interface {
	CloseWithError(err error) error
}

func (job *Job) closeWriter(err error) {
	if job.Writer == nil {
		return
	}

	job.closed.Do(func() {
		if ec, ok := job.Writer.(errCloser); ok && err != nil {
			ec.CloseWithError(err)
			return
		}

		job.Writer.Close()
	})
}

func (job *Job) Finished() bool {
	state := job.State()
	return state == Done || state == Failed || state == Cancelled
}

type Queue struct {
	mu      sync.Mutex
	jobs    []*Job
	next    int
	slots   chan struct{}
	changed func()
	store   string
	pending []Saved
}

func New(changed func()) *Queue {
	if changed == nil {
		changed = func() {}
	}

	return &Queue{slots: make(chan struct{}, parallel), changed: changed}
}

func (queue *Queue) Jobs() []*Job {
	queue.mu.Lock()
	defer queue.mu.Unlock()

	return append([]*Job(nil), queue.jobs...)
}

func (queue *Queue) Active() int {
	count := 0

	for _, job := range queue.Jobs() {
		if !job.Finished() {
			count++
		}
	}

	return count
}

func (queue *Queue) Add(client *sftp.Client, job *Job, onDone func(*Job)) *Job {
	queue.mu.Lock()
	queue.next++
	job.ID = queue.next
	job.client = client
	job.onDone = onDone
	job.ctx, job.cancel = context.WithCancel(context.Background())
	queue.jobs = append(queue.jobs, job)
	queue.mu.Unlock()

	go queue.run(job)
	queue.save()
	queue.changed()
	return job
}

func (queue *Queue) Cancel(id int) {
	for _, job := range queue.Jobs() {
		if job.ID == id && !job.Finished() {
			job.cancel()
		}
	}
}

func (queue *Queue) ClearFinished() {
	queue.mu.Lock()
	live := queue.jobs[:0]
	var stale []Saved
	busy := map[Saved]struct{}{}

	for _, job := range queue.jobs {
		if !job.Finished() {
			live = append(live, job)
			busy[job.saved()] = struct{}{}
			continue
		}

		if job.State() == Failed && resumable(job) {
			stale = append(stale, job.saved())
		}
	}

	for _, saved := range stale {
		if _, ok := busy[saved]; !ok {
			saved.discard()
		}
	}

	queue.jobs = live
	queue.mu.Unlock()
	queue.save()
	queue.changed()
}

func (queue *Queue) run(job *Job) {
	select {
	case queue.slots <- struct{}{}:
	case <-job.ctx.Done():
		job.finish(Cancelled, ErrCancelled)
		queue.save()
		queue.changed()
		return
	}

	defer func() { <-queue.slots }()

	job.state.Store(int32(Running))
	queue.changed()

	stop := make(chan struct{})

	go func() {
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				queue.changed()
			}
		}
	}()

	var err error

	if job.Kind == Upload {
		err = job.upload()
	} else {
		err = job.download()
	}

	close(stop)

	switch {
	case err == nil:
		job.finish(Done, nil)
	case job.ctx.Err() != nil:
		job.finish(Cancelled, ErrCancelled)
	default:
		job.finish(Failed, err)
	}

	queue.save()
	queue.changed()
}

func (job *Job) finish(state State, err error) {
	job.errMu.Lock()
	job.err = err
	job.errMu.Unlock()
	job.closeWriter(err)
	job.state.Store(int32(state))

	if job.onDone != nil {
		job.onDone(job)
	}
}

type counter struct {
	ctx    context.Context
	count  *atomic.Int64
	reader io.Reader
}

func (counter counter) Read(data []byte) (int, error) {
	if err := counter.ctx.Err(); err != nil {
		return 0, err
	}

	count, err := counter.reader.Read(data)
	counter.count.Add(int64(count))
	return count, err
}

func (job *Job) copy(dst io.Writer, src io.Reader) error {
	_, err := io.Copy(dst, counter{ctx: job.ctx, count: &job.done, reader: src})
	return err
}

func (job *Job) upload() error {
	info, err := os.Stat(job.Local)

	if err != nil {
		return err
	}

	if !info.IsDir() {
		job.total.Store(info.Size())
		return job.uploadFile(job.Local, job.Remote)
	}

	var size int64

	filepath.WalkDir(job.Local, func(location string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			if fi, err := entry.Info(); err == nil {
				size += fi.Size()
			}
		}

		return nil
	})

	job.total.Store(size)

	return filepath.WalkDir(job.Local, func(location string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if err := job.ctx.Err(); err != nil {
			return err
		}

		rel, _ := filepath.Rel(job.Local, location)
		dst := path.Join(job.Remote, filepath.ToSlash(rel))

		if entry.IsDir() {
			return job.client.MkdirAll(dst)
		}

		return job.uploadFile(location, dst)
	})
}

func (job *Job) uploadFile(src, dst string) error {
	in, err := os.Open(src)

	if err != nil {
		return err
	}

	defer in.Close()

	if job.Resume && !job.Replace {
		if offset, out := reopen(job.client, in, dst); out != nil {
			return job.resumeFile(in, out, offset)
		}
	}

	err = job.replaceFile(in, dst)

	if errors.Is(err, errInPlace) {
		err = job.writeFile(in, dst)
	}

	if err != nil {
		return err
	}

	job.files.Add(1)
	return nil
}

func reopen(client *sftp.Client, in *os.File, dst string) (int64, *sftp.File) {
	offset := remoteResume(client, in, dst)

	if offset == 0 {
		return 0, nil
	}

	out, err := client.OpenFile(dst, os.O_WRONLY)

	if err != nil {
		return 0, nil
	}

	if _, err := out.Seek(offset, io.SeekStart); err != nil {
		out.Close()
		return 0, nil
	}

	return offset, out
}

func (job *Job) resumeFile(in *os.File, out *sftp.File, offset int64) error {
	_, err := in.Seek(offset, io.SeekStart)

	if err == nil {
		job.done.Add(offset)
		err = job.copy(out, in)
	}

	if cerr := out.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		return err
	}

	job.files.Add(1)
	return nil
}

func (job *Job) writeFile(in *os.File, dst string) error {
	if err := job.ctx.Err(); err != nil {
		return err
	}

	if _, err := in.Seek(0, io.SeekStart); err != nil {
		return err
	}

	_, err := job.client.Lstat(dst)
	created := errors.Is(err, os.ErrNotExist)
	out, err := job.client.Create(dst)

	if err != nil {
		return err
	}

	err = job.copy(out, in)

	if cerr := out.Close(); err == nil {
		err = cerr
	}

	if err != nil && created && job.ctx.Err() != nil {
		job.client.Remove(dst)
	}

	return err
}

func (job *Job) download() error {
	info, err := job.client.Stat(job.Remote)

	if err != nil {
		return err
	}

	if !info.IsDir() {
		job.total.Store(info.Size())

		if job.Writer != nil {
			return job.downloadTo(job.Remote, job.Writer)
		}

		return job.downloadFile(job.Remote, job.Local, info.Size())
	}

	var size int64
	walk := job.client.Walk(job.Remote)

	for walk.Step() {
		if walk.Err() == nil && !walk.Stat().IsDir() {
			size += walk.Stat().Size()
		}
	}

	job.total.Store(size)
	walk = job.client.Walk(job.Remote)

	for walk.Step() {
		if err := walk.Err(); err != nil {
			return err
		}

		if err := job.ctx.Err(); err != nil {
			return err
		}

		dst, ok := localPath(job.Local, job.Remote, walk.Path())

		if !ok {
			return errOutsideFolder
		}

		if walk.Stat().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}

			continue
		}

		if job.complete(dst, walk.Stat().Size()) {
			continue
		}

		if err := job.downloadFile(walk.Path(), dst, walk.Stat().Size()); err != nil {
			return err
		}
	}

	return nil
}

func (job *Job) complete(dst string, size int64) bool {
	if !job.Resume {
		return false
	}

	fi, err := os.Stat(dst)

	if err != nil || fi.Size() != size {
		return false
	}

	job.done.Add(size)
	job.files.Add(1)
	return true
}

func (job *Job) downloadFile(src, dst string, size int64) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	part := dst + PartSuffix
	in, err := job.client.Open(src)

	if err != nil {
		return err
	}

	defer in.Close()

	offset := localResume(part, in, size)
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC

	if offset > 0 {
		flags = os.O_WRONLY | os.O_APPEND
	}

	out, err := os.OpenFile(part, flags, 0o644)

	if err != nil {
		return err
	}

	if _, err := in.Seek(offset, io.SeekStart); err != nil {
		out.Close()
		return err
	}

	job.done.Add(offset)
	err = job.copy(out, in)

	if cerr := out.Close(); err == nil {
		err = cerr
	}

	if err == nil {
		err = os.Rename(part, dst)
	}

	if err != nil {
		if job.ctx.Err() != nil {
			os.Remove(part)
		}

		return err
	}

	job.files.Add(1)
	return nil
}

func (job *Job) downloadTo(src string, writer io.Writer) error {
	in, err := job.client.Open(src)

	if err != nil {
		return err
	}

	defer in.Close()

	if err := job.copy(writer, in); err != nil {
		return err
	}

	job.files.Add(1)
	return nil
}
