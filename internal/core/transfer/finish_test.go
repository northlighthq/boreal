package transfer

import (
	"errors"
	"io"
	"testing"
	"time"
)

func readAll(t *testing.T, reader io.Reader) error {
	t.Helper()
	done := make(chan error, 1)

	go func() {
		_, err := io.ReadAll(reader)
		done <- err
	}()

	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("the reader was left waiting")
		return nil
	}
}

func TestFinishClosesTheWriterWithTheError(t *testing.T) {
	pipeReader, pipeWriter := io.Pipe()
	job := &Job{Writer: pipeWriter}
	lost := errors.New("session dropped")

	job.finish(Failed, lost)

	if err := readAll(t, pipeReader); !errors.Is(err, lost) {
		t.Fatalf("reader got %v, want the failure so a half file isn't kept", err)
	}

	if !errors.Is(job.Err(), lost) {
		t.Fatalf("Err = %v", job.Err())
	}

	job.finish(Failed, lost)
}

func TestFinishClosesTheWriterCleanlyOnSuccess(t *testing.T) {
	pipeReader, pipeWriter := io.Pipe()
	job := &Job{Writer: pipeWriter}

	job.finish(Done, nil)

	if err := readAll(t, pipeReader); err != nil {
		t.Fatalf("reader got %v, want a clean end", err)
	}
}
