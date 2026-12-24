package ui

import (
	"strconv"
	"time"
)

const (
	day   = 24 * time.Hour
	week  = 7 * day
	month = 30 * day
	year  = 365 * day
)

func Ago(moment, now time.Time) string {
	if moment.IsZero() {
		return ""
	}

	wait := now.Sub(moment)

	switch {
	case wait < time.Minute:
		return "now"
	case wait < time.Hour:
		return strconv.Itoa(int(wait/time.Minute)) + "m"
	case wait < day:
		return strconv.Itoa(int(wait/time.Hour)) + "h"
	case wait < week:
		return strconv.Itoa(int(wait/day)) + "d"
	case wait < month:
		return strconv.Itoa(int(wait/week)) + "w"
	case wait < year:
		return strconv.Itoa(int(wait/month)) + "mo"
	}

	return strconv.Itoa(int(wait/year)) + "y"
}
