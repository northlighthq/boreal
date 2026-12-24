package transfer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/northlighthq/windgate/internal/core/config"
)

type Saved struct {
	Kind    Kind   `json:"kind"`
	Name    string `json:"name"`
	Local   string `json:"local"`
	Remote  string `json:"remote"`
	HostID  string `json:"hostId"`
	Replace bool   `json:"replace,omitempty"`
}

func (saved Saved) Job() *Job {
	return &Job{Kind: saved.Kind, Name: saved.Name, Local: saved.Local, Remote: saved.Remote, HostID: saved.HostID, Resume: true, Replace: saved.Replace}
}

func (job *Job) saved() Saved {
	return Saved{Kind: job.Kind, Name: job.Name, Local: job.Local, Remote: job.Remote, HostID: job.HostID, Replace: job.Replace}
}

func (saved Saved) discard() {
	if saved.Kind == Download && saved.Local != "" {
		os.Remove(saved.Local + PartSuffix)
	}
}

func (queue *Queue) Persist(path string) {
	queue.mu.Lock()
	queue.store = path

	if raw, err := os.ReadFile(path); err == nil {
		json.Unmarshal(raw, &queue.pending)
	}

	queue.mu.Unlock()
	queue.changed()
}

func (queue *Queue) Pending() []Saved {
	queue.mu.Lock()
	defer queue.mu.Unlock()

	return append([]Saved(nil), queue.pending...)
}

func (queue *Queue) TakePending(hostID string) []Saved {
	if hostID == "" {
		return nil
	}

	queue.mu.Lock()
	var out []Saved
	kept := queue.pending[:0]

	for _, saved := range queue.pending {
		if saved.HostID == hostID {
			out = append(out, saved)
			continue
		}

		kept = append(kept, saved)
	}

	queue.pending = kept
	queue.mu.Unlock()

	if len(out) > 0 {
		queue.save()
	}

	return out
}

func (queue *Queue) Dismiss(saved Saved) {
	queue.mu.Lock()

	for index, pending := range queue.pending {
		if pending == saved {
			queue.pending = append(queue.pending[:index], queue.pending[index+1:]...)
			saved.discard()
			break
		}
	}

	queue.mu.Unlock()
	queue.save()
	queue.changed()
}

func (queue *Queue) save() {
	queue.mu.Lock()
	path := queue.store
	out := append([]Saved(nil), queue.pending...)
	seen := map[Saved]struct{}{}

	for _, saved := range out {
		seen[saved] = struct{}{}
	}

	for _, job := range queue.jobs {
		if job.State() == Done {
			seen[job.saved()] = struct{}{}
		}
	}

	for _, job := range queue.jobs {
		if state := job.State(); (state == Done || state == Cancelled) || !resumable(job) {
			continue
		}

		saved := job.saved()

		if _, ok := seen[saved]; ok {
			continue
		}

		seen[saved] = struct{}{}
		out = append(out, saved)
	}

	queue.mu.Unlock()

	if path == "" {
		return
	}

	if len(out) == 0 {
		os.Remove(path)
		return
	}

	if raw, err := json.Marshal(out); err == nil {
		config.WriteAtomic(path, raw)
	}
}

func resumable(job *Job) bool {
	if job.Transient || job.Writer != nil || job.Local == "" || job.HostID == "" {
		return false
	}

	tmp, err := filepath.Abs(os.TempDir())

	if err != nil {
		return true
	}

	return !strings.HasPrefix(strings.ToLower(filepath.Clean(job.Local)), strings.ToLower(tmp)+string(filepath.Separator))
}
