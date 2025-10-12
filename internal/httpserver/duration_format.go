package httpserver

import (
	"fmt"
	"time"
)

func formatApproxDuration(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	if d < time.Second {
		return "<1s"
	}

	d = d.Round(time.Second)

	if d >= 24*time.Hour {
		days := d / (24 * time.Hour)
		remainder := d % (24 * time.Hour)
		hours := remainder / time.Hour
		if hours > 0 {
			return fmt.Sprintf("%dd %dh", days, hours)
		}
		return fmt.Sprintf("%dd", days)
	}

	if d >= time.Hour {
		hours := d / time.Hour
		remainder := d % time.Hour
		minutes := remainder / time.Minute
		if minutes > 0 {
			return fmt.Sprintf("%dh %dm", hours, minutes)
		}
		return fmt.Sprintf("%dh", hours)
	}

	if d >= time.Minute {
		minutes := d / time.Minute
		remainder := d % time.Minute
		seconds := remainder / time.Second
		if minutes >= 10 || seconds == 0 {
			return fmt.Sprintf("%dm", minutes)
		}
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	}

	seconds := d / time.Second
	return fmt.Sprintf("%ds", seconds)
}
