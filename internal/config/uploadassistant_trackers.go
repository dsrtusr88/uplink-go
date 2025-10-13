package config

import (
	"sort"
	"strings"
)

// UploadAssistantTrackerCodes returns tracker identifiers referenced in the current configuration.
func (c Config) UploadAssistantTrackerCodes() []string {
	seen := make(map[string]struct{})
	add := func(code string) {
		trimmed := strings.ToUpper(strings.TrimSpace(code))
		if trimmed == "" {
			return
		}
		if _, ok := seen[trimmed]; ok {
			return
		}
		seen[trimmed] = struct{}{}
	}

	// Trackers defined through the builder entries.
	for _, entry := range c.UploadAssistantEntries {
		if !strings.EqualFold(strings.TrimSpace(entry.Section), "TRACKERS") {
			continue
		}
		if entry.Subsection != "" {
			add(entry.Subsection)
			continue
		}
		if strings.EqualFold(strings.TrimSpace(entry.Key), "default_trackers") {
			for _, part := range strings.Split(entry.Value, ",") {
				add(part)
			}
		}
	}

	// Fall back to parsing the raw config when entries are not structured.
	if c.UploadAssistantConfig != "" {
		for _, line := range strings.Split(c.UploadAssistantConfig, "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(strings.ToLower(line), "default_trackers") {
				continue
			}
			if idx := strings.Index(line, "="); idx >= 0 {
				values := strings.Split(line[idx+1:], ",")
				for _, v := range values {
					add(strings.Trim(v, " \"'[]"))
				}
			}
		}
	}

	out := make([]string, 0, len(seen))
	for tracker := range seen {
		out = append(out, tracker)
	}
	if len(out) == 0 {
		return nil
	}
	// Deterministic ordering for downstream consumers.
	sort.Strings(out)
	return out
}
