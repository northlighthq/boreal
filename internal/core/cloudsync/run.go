package cloudsync

import (
	"context"
	"errors"
	"time"

	"github.com/northlighthq/windgate/internal/core/vault"
)

type Result struct {
	Merged    vault.Data
	Conflicts []Conflict
}

func Run(ctx context.Context, store Store, key Key, device string, local vault.Data, state vault.SyncState, choices Choices) (Result, error) {
	raw, err := store.Load(ctx)

	if errors.Is(err, ErrNoFile) {
		return Result{Merged: local}, push(ctx, store, key, device, local)
	}

	if err != nil {
		return Result{}, err
	}

	remote, err := Unseal(raw, key)

	if err != nil {
		return Result{}, err
	}

	var base vault.Data

	if state.Base != nil {
		base = *state.Base
	}

	merged, conflicts := Merge(base, local, remote.Data, remote.Device)
	merged, conflicts, err = applyChoices(merged, conflicts, choices)

	if err != nil {
		return Result{}, err
	}

	result := Result{Merged: merged, Conflicts: conflicts}

	if len(conflicts) > 0 {
		return result, nil
	}

	return result, push(ctx, store, key, device, merged)
}

func push(ctx context.Context, store Store, key Key, device string, data vault.Data) error {
	sealed, err := Seal(key, Snapshot{Device: device, Saved: time.Now(), Data: data})

	if err != nil {
		return err
	}

	return store.Save(ctx, sealed)
}

func applyChoices(merged vault.Data, conflicts []Conflict, choices Choices) (vault.Data, []Conflict, error) {
	var open []Conflict

	for _, conflict := range conflicts {
		useRemote, chosen := choices[conflict.Key()]

		if !chosen {
			open = append(open, conflict)
			continue
		}

		resolved, err := Resolve(merged, conflict, useRemote)

		if err != nil {
			return merged, nil, err
		}

		merged = resolved
	}

	return merged, open, nil
}
