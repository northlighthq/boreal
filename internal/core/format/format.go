package format

import (
	"fmt"
	"time"
)

func Size(count int64) string {
	const unit = 1024

	if count < unit {
		return fmt.Sprintf("%d B", count)
	}

	div, exp := int64(unit), 0

	for middle := count / unit; middle >= unit; middle /= unit {
		div *= unit
		exp++
	}

	return fmt.Sprintf("%.1f %cB", float64(count)/float64(div), "KMGTPE"[exp])
}

func FileTime(moment time.Time) string {
	if moment.IsZero() {
		return ""
	}

	now := time.Now()

	switch {
	case moment.Year() == now.Year() && moment.YearDay() == now.YearDay():
		return "Today, " + moment.Format("15:04")
	case moment.Year() == now.Year():
		return moment.Format("Jan 2, 15:04")
	default:
		return moment.Format("Jan 2, 2006")
	}
}

func Uptime(wait time.Duration) string {
	days := int(wait.Hours()) / 24
	hours := int(wait.Hours()) % 24
	mins := int(wait.Minutes()) % 60

	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	default:
		return fmt.Sprintf("%dm", mins)
	}
}
