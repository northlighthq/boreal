package edits

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/northlighthq/windgate/internal/core/config"
)

const (
	infoFile  = "draft.json"
	aliveFile = "in-use"
	fileDir   = "file"
	beatEvery = 5 * time.Second
	abandoned = 20 * time.Second
	idSize    = 8
)

type Stamp struct {
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

func StampOf(info fs.FileInfo) Stamp {
	return Stamp{Size: info.Size(), Modified: info.ModTime()}
}

func (s Stamp) Same(o Stamp) bool {
	return s.Size == o.Size && s.Modified.Equal(o.Modified)
}

type Draft struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	HostID  string `json:"hostId"`
	Remote  string `json:"remote"`
	Base    Stamp  `json:"base"`
	Synced  Stamp  `json:"synced"`
	Sending bool   `json:"sending,omitempty"`
}

type Store struct {
	mu   sync.Mutex
	root string
	held map[string]Draft
	done chan struct{}
	once sync.Once
}

func Open(root string) *Store {
	s := &Store{root: root, held: map[string]Draft{}, done: make(chan struct{})}
	go s.beat()
	return s
}

func (s *Store) New(hostID, remote, name string) (Draft, error) {
	raw := make([]byte, idSize)
	rand.Read(raw)
	d := Draft{ID: hex.EncodeToString(raw), Name: name, HostID: hostID, Remote: remote}

	if err := os.MkdirAll(filepath.Dir(s.Path(d)), 0o700); err != nil {
		return Draft{}, err
	}

	if err := s.touch(d.ID); err != nil {
		os.RemoveAll(s.dir(d.ID))
		return Draft{}, err
	}

	s.mu.Lock()
	s.held[d.ID] = d
	s.mu.Unlock()
	return d, nil
}

func (s *Store) Path(d Draft) string {
	return filepath.Join(s.dir(d.ID), fileDir, d.Name)
}

func (s *Store) Save(d Draft) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.held[d.ID]; !ok {
		return fs.ErrNotExist
	}

	s.held[d.ID] = d
	raw, err := json.Marshal(d)

	if err != nil {
		return err
	}

	return config.WriteAtomic(filepath.Join(s.dir(d.ID), infoFile), raw)
}

func (s *Store) Holds(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, ok := s.held[id]
	return ok
}

func (s *Store) beat() {
	tick := time.NewTicker(beatEvery)
	defer tick.Stop()

	for {
		select {
		case <-s.done:
			return
		case <-tick.C:
		}

		s.mu.Lock()

		for id := range s.held {
			s.touch(id)
		}

		s.mu.Unlock()
	}
}

func (s *Store) Discard(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.held[id]; !ok {
		return
	}

	delete(s.held, id)
	os.RemoveAll(s.dir(id))
}

func (s *Store) Unsaved() []Draft {
	s.mu.Lock()
	defer s.mu.Unlock()

	var out []Draft

	for _, d := range s.held {
		if s.dirty(d) {
			out = append(out, d)
		}
	}

	slices.SortFunc(out, func(a, b Draft) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	return out
}

func (s *Store) Adopt() []Draft {
	s.mu.Lock()
	defer s.mu.Unlock()

	found, err := os.ReadDir(s.root)

	if err != nil {
		return nil
	}

	var out []Draft

	for _, entry := range found {
		id := entry.Name()

		if _, ok := s.held[id]; ok || !entry.IsDir() || s.inUse(id) {
			continue
		}

		raw, err := os.ReadFile(filepath.Join(s.dir(id), infoFile))

		if os.IsNotExist(err) {
			os.RemoveAll(s.dir(id))
			continue
		}

		var d Draft

		if err != nil || json.Unmarshal(raw, &d) != nil || d.ID != id || d.Name != filepath.Base(d.Name) {
			continue
		}

		if !s.dirty(d) {
			os.RemoveAll(s.dir(id))
			continue
		}

		s.touch(id)
		s.held[id] = d
		out = append(out, d)
	}

	return out
}

func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.once.Do(func() { close(s.done) })

	for id, d := range s.held {
		delete(s.held, id)

		if s.dirty(d) {
			os.Remove(filepath.Join(s.dir(id), aliveFile))
			continue
		}

		os.RemoveAll(s.dir(id))
	}
}

func (s *Store) dirty(d Draft) bool {
	info, err := os.Stat(s.Path(d))

	if err != nil || d.Synced.Modified.IsZero() {
		return false
	}

	return d.Sending || !d.Synced.Same(StampOf(info))
}

func (s *Store) dir(id string) string {
	return filepath.Join(s.root, id)
}

func (s *Store) inUse(id string) bool {
	info, err := os.Stat(filepath.Join(s.dir(id), aliveFile))
	return err == nil && time.Since(info.ModTime()) < abandoned
}

func (s *Store) touch(id string) error {
	return os.WriteFile(filepath.Join(s.dir(id), aliveFile), nil, 0o600)
}
