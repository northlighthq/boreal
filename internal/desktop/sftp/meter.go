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

func (m *meter) sample(now time.Time, done int64) {
	if m.bytes == 0 || done < m.bytes {
		m.at, m.bytes, m.rate = now, done, 0
		return
	}

	elapsed := now.Sub(m.at)

	if elapsed < meterStep {
		return
	}

	latest := float64(done-m.bytes) / elapsed.Seconds()

	if m.rate == 0 {
		m.rate = latest
	}

	m.rate += (latest - m.rate) * meterRecent
	m.at, m.bytes = now, done
}

func (m *meter) label(now time.Time, done, total int64) string {
	m.sample(now, done)

	if m.rate < 1 {
		return ""
	}

	speed := " · " + format.Size(int64(m.rate)) + "/s"

	if total <= done {
		return speed
	}

	return speed + " · " + remaining(time.Duration(float64(total-done)/m.rate*float64(time.Second))) + " left"
}

func remaining(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", max(int(d.Seconds()), 1))
	}

	return format.Uptime(d)
}
