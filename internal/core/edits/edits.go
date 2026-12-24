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

func (stamp Stamp) Same(other Stamp) bool {
	return stamp.Size == other.Size && stamp.Modified.Equal(other.Modified)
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
	store := &Store{root: root, held: map[string]Draft{}, done: make(chan struct{})}
	go store.beat()
	return store
}

func (store *Store) New(hostID, remote, name string) (Draft, error) {
	raw := make([]byte, idSize)
	rand.Read(raw)
	draft := Draft{ID: hex.EncodeToString(raw), Name: name, HostID: hostID, Remote: remote}

	if err := os.MkdirAll(filepath.Dir(store.Path(draft)), 0o700); err != nil {
		return Draft{}, err
	}

	if err := store.touch(draft.ID); err != nil {
		os.RemoveAll(store.dir(draft.ID))
		return Draft{}, err
	}

	store.mu.Lock()
	store.held[draft.ID] = draft
	store.mu.Unlock()
	return draft, nil
}

func (store *Store) Path(draft Draft) string {
	return filepath.Join(store.dir(draft.ID), fileDir, draft.Name)
}

func (store *Store) Save(draft Draft) error {
	store.mu.Lock()
	defer store.mu.Unlock()

	if _, ok := store.held[draft.ID]; !ok {
		return fs.ErrNotExist
	}

	store.held[draft.ID] = draft
	raw, err := json.Marshal(draft)

	if err != nil {
		return err
	}

	return config.WriteAtomic(filepath.Join(store.dir(draft.ID), infoFile), raw)
}

func (store *Store) Holds(id string) bool {
	store.mu.Lock()
	defer store.mu.Unlock()

	_, ok := store.held[id]
	return ok
}

func (store *Store) beat() {
	tick := time.NewTicker(beatEvery)
	defer tick.Stop()

	for {
		select {
		case <-store.done:
			return
		case <-tick.C:
		}

		store.mu.Lock()

		for id := range store.held {
			store.touch(id)
		}

		store.mu.Unlock()
	}
}

func (store *Store) Discard(id string) {
	store.mu.Lock()
	defer store.mu.Unlock()

	if _, ok := store.held[id]; !ok {
		return
	}

	delete(store.held, id)
	os.RemoveAll(store.dir(id))
}

func (store *Store) Unsaved() []Draft {
	store.mu.Lock()
	defer store.mu.Unlock()

	var out []Draft

	for _, draft := range store.held {
		if store.dirty(draft) {
			out = append(out, draft)
		}
	}

	slices.SortFunc(out, func(first, second Draft) int { return strings.Compare(first.Name+first.ID, second.Name+second.ID) })
	return out
}

func (store *Store) Adopt() []Draft {
	store.mu.Lock()
	defer store.mu.Unlock()

	found, err := os.ReadDir(store.root)

	if err != nil {
		return nil
	}

	var out []Draft

	for _, entry := range found {
		id := entry.Name()

		if _, ok := store.held[id]; ok || !entry.IsDir() || store.inUse(id) {
			continue
		}

		raw, err := os.ReadFile(filepath.Join(store.dir(id), infoFile))

		if os.IsNotExist(err) {
			os.RemoveAll(store.dir(id))
			continue
		}

		var draft Draft

		if err != nil || json.Unmarshal(raw, &draft) != nil || draft.ID != id || draft.Name != filepath.Base(draft.Name) {
			continue
		}

		if !store.dirty(draft) {
			os.RemoveAll(store.dir(id))
			continue
		}

		store.touch(id)
		store.held[id] = draft
		out = append(out, draft)
	}

	return out
}

func (store *Store) Close() {
	store.mu.Lock()
	defer store.mu.Unlock()

	store.once.Do(func() { close(store.done) })

	for id, draft := range store.held {
		delete(store.held, id)

		if store.dirty(draft) {
			os.Remove(filepath.Join(store.dir(id), aliveFile))
			continue
		}

		os.RemoveAll(store.dir(id))
	}
}

func (store *Store) dirty(draft Draft) bool {
	info, err := os.Stat(store.Path(draft))

	if err != nil || draft.Synced.Modified.IsZero() {
		return false
	}

	return draft.Sending || !draft.Synced.Same(StampOf(info))
}

func (store *Store) dir(id string) string {
	return filepath.Join(store.root, id)
}

func (store *Store) inUse(id string) bool {
	info, err := os.Stat(filepath.Join(store.dir(id), aliveFile))
	return err == nil && time.Since(info.ModTime()) < abandoned
}

func (store *Store) touch(id string) error {
	return os.WriteFile(filepath.Join(store.dir(id), aliveFile), nil, 0o600)
}
