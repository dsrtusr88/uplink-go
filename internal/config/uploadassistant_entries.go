package config

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// UploadAssistantValueType represents the supported value kinds when building
// Upload Assistant's config.py structure.
type UploadAssistantValueType string

const (
	UploadAssistantValueString UploadAssistantValueType = "string"
	UploadAssistantValueBool   UploadAssistantValueType = "bool"
	UploadAssistantValueInt    UploadAssistantValueType = "int"
	UploadAssistantValueFloat  UploadAssistantValueType = "float"
	UploadAssistantValueList   UploadAssistantValueType = "list"
	UploadAssistantValueNone   UploadAssistantValueType = "none"
)

// Label returns a human readable description suitable for UI dropdowns.
func (t UploadAssistantValueType) Label() string {
	switch t {
	case UploadAssistantValueString:
		return "String"
	case UploadAssistantValueBool:
		return "Boolean"
	case UploadAssistantValueInt:
		return "Integer"
	case UploadAssistantValueFloat:
		return "Float"
	case UploadAssistantValueList:
		return "List"
	case UploadAssistantValueNone:
		return "None"
	default:
		return string(t)
	}
}

// Valid reports whether the provided type is one of the supported value kinds.
func (t UploadAssistantValueType) Valid() bool {
	switch t {
	case UploadAssistantValueString,
		UploadAssistantValueBool,
		UploadAssistantValueInt,
		UploadAssistantValueFloat,
		UploadAssistantValueList,
		UploadAssistantValueNone:
		return true
	default:
		return false
	}
}

// UploadAssistantEntry represents a single config value within Upload
// Assistant's config.py structure. Values are grouped by Section and optional
// Subsection (e.g. DEFAULT, TRACKERS/ACM).
type UploadAssistantEntry struct {
	Section    string                   `json:"section"`
	Subsection string                   `json:"subsection,omitempty"`
	Key        string                   `json:"key"`
	Type       UploadAssistantValueType `json:"type"`
	Value      string                   `json:"value,omitempty"`
	Values     []string                 `json:"values,omitempty"`
}

// clone returns a shallow copy of the entry ensuring slice data is duplicated.
func (e UploadAssistantEntry) clone() UploadAssistantEntry {
	out := e
	if len(e.Values) > 0 {
		out.Values = append([]string(nil), e.Values...)
	}
	return out
}

// normalized trims surrounding whitespace from Section/Subsection/Key and the
// raw string Value. List values retain user provided whitespace for each item
// so Upload Assistant receives the exact content.
func (e UploadAssistantEntry) normalized() UploadAssistantEntry {
	out := e.clone()
	out.Section = strings.TrimSpace(out.Section)
	out.Subsection = strings.TrimSpace(out.Subsection)
	out.Key = strings.TrimSpace(out.Key)
	if out.Type != UploadAssistantValueList {
		out.Value = strings.TrimSpace(out.Value)
	}
	return out
}

// toPythonLiteral converts the entry into a Python literal representation that
// can be embedded directly inside config.py.
func (e UploadAssistantEntry) toPythonLiteral() (string, error) {
	switch e.Type {
	case UploadAssistantValueString:
		return strconv.Quote(e.Value), nil
	case UploadAssistantValueBool:
		v, ok := parseBool(e.Value)
		if !ok {
			return "", fmt.Errorf("invalid boolean %q for %s.%s", e.Value, e.Section, e.Key)
		}
		if v {
			return "True", nil
		}
		return "False", nil
	case UploadAssistantValueInt:
		if _, err := strconv.Atoi(e.Value); err != nil {
			return "", fmt.Errorf("invalid integer %q for %s.%s", e.Value, e.Section, e.Key)
		}
		return e.Value, nil
	case UploadAssistantValueFloat:
		f, err := strconv.ParseFloat(e.Value, 64)
		if err != nil {
			return "", fmt.Errorf("invalid float %q for %s.%s", e.Value, e.Section, e.Key)
		}
		// Preserve sensible precision but avoid trailing zeros by using -1.
		return strconv.FormatFloat(f, 'f', -1, 64), nil
	case UploadAssistantValueList:
		items := make([]string, 0, len(e.Values))
		for _, item := range e.Values {
			// List items should behave like plain strings; trim CRLF endings
			// but keep intentional leading/trailing spaces.
			cleaned := strings.TrimSuffix(strings.TrimSuffix(item, "\r"), "\n")
			items = append(items, strconv.Quote(cleaned))
		}
		return "[" + strings.Join(items, ", ") + "]", nil
	case UploadAssistantValueNone:
		return "None", nil
	default:
		return "", fmt.Errorf("unknown Upload Assistant value type %q", e.Type)
	}
}

// UploadAssistantValueTypes returns the supported types in a stable order for
// rendering in templates.
func UploadAssistantValueTypes() []UploadAssistantValueType {
	return []UploadAssistantValueType{
		UploadAssistantValueString,
		UploadAssistantValueBool,
		UploadAssistantValueInt,
		UploadAssistantValueFloat,
		UploadAssistantValueList,
		UploadAssistantValueNone,
	}
}

type uaSection struct {
	Values      map[string]string
	Subsections map[string]map[string]string
}

func ensureSection(m map[string]*uaSection, section string) *uaSection {
	sec, ok := m[section]
	if !ok {
		sec = &uaSection{
			Values:      make(map[string]string),
			Subsections: make(map[string]map[string]string),
		}
		m[section] = sec
	}
	return sec
}

// BuildUploadAssistantConfig converts the structured entries into the Python
// dictionary representation expected by Upload Assistant. When no entries are
// provided an empty string is returned so callers can avoid writing config.py.
func BuildUploadAssistantConfig(entries []UploadAssistantEntry) (string, error) {
	sections := make(map[string]*uaSection)
	for _, raw := range entries {
		entry := raw.normalized()
		if entry.Section == "" || entry.Key == "" {
			continue
		}
		if !entry.Type.Valid() {
			return "", fmt.Errorf("invalid Upload Assistant value type %q", entry.Type)
		}
		literal, err := entry.toPythonLiteral()
		if err != nil {
			return "", err
		}
		sec := ensureSection(sections, entry.Section)
		if entry.Subsection == "" {
			sec.Values[entry.Key] = literal
			continue
		}
		subsection := sec.Subsections[entry.Subsection]
		if subsection == nil {
			subsection = make(map[string]string)
			sec.Subsections[entry.Subsection] = subsection
		}
		subsection[entry.Key] = literal
	}

	if len(sections) == 0 {
		return "", nil
	}

	// Render deterministically by sorting sections, subsections, and keys.
	sectionNames := make([]string, 0, len(sections))
	for name := range sections {
		sectionNames = append(sectionNames, name)
	}
	sort.Strings(sectionNames)

	var b strings.Builder
	b.WriteString("config = {\n")
	for _, sectionName := range sectionNames {
		sec := sections[sectionName]
		b.WriteString(fmt.Sprintf("    %q: {\n", sectionName))

		valueKeys := make([]string, 0, len(sec.Values))
		for key := range sec.Values {
			valueKeys = append(valueKeys, key)
		}
		sort.Strings(valueKeys)
		for _, key := range valueKeys {
			b.WriteString(fmt.Sprintf("        %q: %s,\n", key, sec.Values[key]))
		}

		subNames := make([]string, 0, len(sec.Subsections))
		for name := range sec.Subsections {
			subNames = append(subNames, name)
		}
		sort.Strings(subNames)
		for _, subName := range subNames {
			entries := sec.Subsections[subName]
			b.WriteString(fmt.Sprintf("        %q: {\n", subName))

			keys := make([]string, 0, len(entries))
			for key := range entries {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				b.WriteString(fmt.Sprintf("            %q: %s,\n", key, entries[key]))
			}

			b.WriteString("        },\n")
		}

		b.WriteString("    },\n")
	}
	b.WriteString("}\n")
	return b.String(), nil
}

// MarshalUploadAssistantEntries renders the provided entries as a JSON string
// with stable ordering, suitable for persisting inside the YAML config file.
func MarshalUploadAssistantEntries(entries []UploadAssistantEntry) (string, error) {
	if len(entries) == 0 {
		return "", nil
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// UnmarshalUploadAssistantEntries parses the JSON representation previously
// produced by MarshalUploadAssistantEntries.
func UnmarshalUploadAssistantEntries(raw string) ([]UploadAssistantEntry, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var entries []UploadAssistantEntry
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// UploadAssistantConfigPy renders the Upload Assistant configuration either by
// using the structured entries captured in Config or, when absent, the legacy
// raw config.py contents. Callers receive a trimmed string suitable for writing
// to disk.
func (c Config) UploadAssistantConfigPy() (string, error) {
	entries := c.UploadAssistantEntries
	if tmdbEntry := c.makeDefaultTMDBEntry(); tmdbEntry != nil {
		entries = append([]UploadAssistantEntry(nil), entries...)
		entries = append(entries, *tmdbEntry)
	}

	if len(entries) == 0 {
		return strings.TrimSpace(c.UploadAssistantConfig), nil
	}
	rendered, err := BuildUploadAssistantConfig(entries)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(rendered), nil
}

func (c Config) makeDefaultTMDBEntry() *UploadAssistantEntry {
	key := strings.TrimSpace(c.TMDBKey)
	if key == "" {
		return nil
	}
	for _, entry := range c.UploadAssistantEntries {
		if strings.EqualFold(entry.Section, "DEFAULT") && strings.EqualFold(entry.Key, "tmdb_api") {
			return nil
		}
	}
	return &UploadAssistantEntry{
		Section: "DEFAULT",
		Key:     "tmdb_api",
		Type:    UploadAssistantValueString,
		Value:   key,
	}
}
