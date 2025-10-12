package httpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

func friendlyRadarrError(err error, timeout time.Duration) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.Canceled):
		if timeout > 0 {
			return fmt.Sprintf("Radarr did not respond within %s", formatApproxDuration(timeout))
		}
		return "Radarr request was canceled before it finished"
	case errors.Is(err, context.DeadlineExceeded):
		if timeout > 0 {
			return fmt.Sprintf("Radarr request timed out after %s", formatApproxDuration(timeout))
		}
		return "Radarr request timed out"
	}

	msg := err.Error()
	msg = strings.TrimPrefix(msg, "radarr request: ")
	msg = strings.TrimPrefix(msg, "Radarr request: ")
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return "Radarr returned an unknown error"
	}
	return msg
}
