package settings

import "github.com/northlighthq/windgate/internal/desktop/base"

type async struct {
	done chan error
}

func (work *async) busy() bool {
	return work.done != nil
}

func (work *async) run(app base.Host, run func() error) {
	done := make(chan error, 1)
	work.done = done

	go func() {
		done <- run()
		app.Invalidate()
	}()
}

func (work *async) poll() (error, bool) {
	if work.done == nil {
		return nil, false
	}

	select {
	case err := <-work.done:
		work.done = nil
		return err, true
	default:
		return nil, false
	}
}
