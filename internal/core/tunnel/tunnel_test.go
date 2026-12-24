package tunnel

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
)

func TestStoppingWhileConnectingStaysStopped(t *testing.T) {
	release := make(chan struct{})
	returned := make(chan struct{})
	var failed atomic.Int32

	manager := New(func(ctx context.Context, forward vault.Forward) (*sshx.Client, error) {
		<-release
		defer close(returned)
		return nil, errors.New("too slow")
	})
	manager.OnNotify(func(string, string) {}, func(string, string) {}, func(string, string) { failed.Add(1) })

	forward := vault.Forward{ID: "db", Label: "db"}
	manager.Start(forward)

	if st, ok := manager.State(forward.ID); !ok || !st.Starting {
		t.Fatalf("state after Start = %+v, %v", st, ok)
	}

	manager.Stop(forward.ID)
	close(release)
	<-returned
	time.Sleep(50 * time.Millisecond)

	if st, ok := manager.State(forward.ID); ok {
		t.Fatalf("a stopped tunnel came back: %+v", st)
	}

	if failed.Load() != 0 {
		t.Fatal("a tunnel the user stopped must not report a failure")
	}
}
