package keyring

import (
	"errors"
	"sync"
)

var (
	ErrUnsupported = errors.New("keyring: no system keyring is available")
	ErrNotFound    = errors.New("keyring: secret not found")
	ErrDismissed   = errors.New("keyring: the request was dismissed")
)

const migratedLabel = "Windgate vault key"

type backend struct {
	set func(id, label string, secret []byte) error
	get func(id string) ([]byte, error)
	del func(id string) error
}

type store struct {
	set func(service, id, label string, secret []byte) error
	get func(service, id string) ([]byte, error)
	del func(service, id string) error
}

var (
	mu     sync.Mutex
	system = store{set: systemSet, get: systemGet, del: systemDelete}
	active = backend{set: appSet, get: appGet, del: appDelete}
)

func Set(id, label string, secret []byte) error {
	return current().set(id, label, secret)
}

func Get(id string) ([]byte, error) {
	return current().get(id)
}

func Delete(id string) error {
	return current().del(id)
}

func UseMemory() {
	store := map[string][]byte{}
	var lock sync.Mutex

	mu.Lock()
	defer mu.Unlock()

	active = backend{
		set: func(id, label string, secret []byte) error {
			lock.Lock()
			defer lock.Unlock()
			store[id] = append([]byte(nil), secret...)
			return nil
		},
		get: func(id string) ([]byte, error) {
			lock.Lock()
			defer lock.Unlock()

			if value, ok := store[id]; ok {
				return append([]byte(nil), value...), nil
			}

			return nil, ErrNotFound
		},
		del: func(id string) error {
			lock.Lock()
			defer lock.Unlock()
			delete(store, id)
			return nil
		},
	}
}

func appSet(id, label string, secret []byte) error {
	return system.set(appService, id, label, secret)
}

func appGet(id string) ([]byte, error) {
	secret, err := system.get(appService, id)

	if !errors.Is(err, ErrNotFound) {
		return secret, err
	}

	legacy, legacyErr := system.get(legacyService, id)

	if legacyErr != nil {
		return nil, err
	}

	if setErr := system.set(appService, id, migratedLabel, legacy); setErr == nil {
		system.del(legacyService, id)
	}

	return legacy, nil
}

func appDelete(id string) error {
	system.del(legacyService, id)

	return system.del(appService, id)
}

func current() backend {
	mu.Lock()
	defer mu.Unlock()

	return active
}
