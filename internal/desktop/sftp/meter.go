package sftp

import (
	"fmt"
	"time"

	"github.com/northlighthq/windgate/internal/core/format"
)

const (
	meterStep   = 500 * time.Millisecond
	meterRecent = 0.3
)

type meter struct {
	at    time.Time
	bytes int64
	rate  float64
}

func (meter *meter) sample(now time.Time, done int64) {
	if meter.bytes == 0 || done < meter.bytes {
		meter.at, meter.bytes, meter.rate = now, done, 0
		return
	}

	elapsed := now.Sub(meter.at)

	if elapsed < meterStep {
		return
	}

	latest := float64(done-meter.bytes) / elapsed.Seconds()

	if meter.rate == 0 {
		meter.rate = latest
	}

	meter.rate += (latest - meter.rate) * meterRecent
	meter.at, meter.bytes = now, done
}

func (meter *meter) parts(now time.Time, done, total int64) (string, string) {
	meter.sample(now, done)

	if meter.rate < 1 {
		return "", ""
	}

	speed := format.Size(int64(meter.rate)) + "/s"

	if total <= done {
		return speed, ""
	}

	return speed, remaining(time.Duration(float64(total-done) / meter.rate * float64(time.Second)))
}

func remaining(wait time.Duration) string {
	if wait < time.Minute {
		return fmt.Sprintf("%ds", max(int(wait.Seconds()), 1))
	}

	return format.Uptime(wait)
}
