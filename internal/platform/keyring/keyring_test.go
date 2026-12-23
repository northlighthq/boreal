package keyring

import (
	"errors"
	"testing"
)

type fakeStore struct {
	secrets map[string][]byte
	failSet bool
}

func useFakeStore(t *testing.T, failSet bool) *fakeStore {
	t.Helper()
	fake := &fakeStore{secrets: map[string][]byte{}, failSet: failSet}
	previous := system
	system = store{
		set: func(service, id, label string, secret []byte) error {
			if fake.failSet {
				return errors.New("keyring: set failed")
			}

			fake.secrets[service+"/"+id] = secret
			return nil
		},
		get: func(service, id string) ([]byte, error) {
			if secret, ok := fake.secrets[service+"/"+id]; ok {
				return secret, nil
			}

			return nil, ErrNotFound
		},
		del: func(service, id string) error {
			delete(fake.secrets, service+"/"+id)
			return nil
		},
	}
	t.Cleanup(func() { system = previous })

	return fake
}

func TestGetMovesLegacySecret(t *testing.T) {
	fake := useFakeStore(t, false)
	fake.secrets[legacyService+"/vault"] = []byte("key")

	got, err := appGet("vault")

	if err != nil || string(got) != "key" {
		t.Fatalf("got %q, %v, want key", got, err)
	}

	if string(fake.secrets[appService+"/vault"]) != "key" {
		t.Fatalf("got no secret under %s, want it copied", appService)
	}

	if _, ok := fake.secrets[legacyService+"/vault"]; ok {
		t.Fatalf("got legacy secret still present, want it deleted")
	}
}

func TestGetPrefersCurrentSecret(t *testing.T) {
	fake := useFakeStore(t, false)
	fake.secrets[appService+"/vault"] = []byte("current")
	fake.secrets[legacyService+"/vault"] = []byte("legacy")

	got, err := appGet("vault")

	if err != nil || string(got) != "current" {
		t.Fatalf("got %q, %v, want current", got, err)
	}

	if string(fake.secrets[legacyService+"/vault"]) != "legacy" {
		t.Fatalf("got legacy secret changed, want it untouched")
	}
}

func TestGetMissingSecret(t *testing.T) {
	useFakeStore(t, false)

	if _, err := appGet("vault"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestGetKeepsLegacySecretWhenCopyFails(t *testing.T) {
	fake := useFakeStore(t, true)
	fake.secrets[legacyService+"/vault"] = []byte("key")

	got, err := appGet("vault")

	if err != nil || string(got) != "key" {
		t.Fatalf("got %q, %v, want key", got, err)
	}

	if string(fake.secrets[legacyService+"/vault"]) != "key" {
		t.Fatalf("got legacy secret deleted, want it kept")
	}
}

func TestDeleteRemovesBothServices(t *testing.T) {
	fake := useFakeStore(t, false)
	fake.secrets[appService+"/vault"] = []byte("current")
	fake.secrets[legacyService+"/vault"] = []byte("legacy")

	if err := appDelete("vault"); err != nil {
		t.Fatal(err)
	}

	if len(fake.secrets) != 0 {
		t.Fatalf("got %d secrets left, want none", len(fake.secrets))
	}
}
