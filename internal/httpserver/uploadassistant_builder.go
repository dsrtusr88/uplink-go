package httpserver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/dsrtusr88/uplink-go/internal/config"
)

type uploadAssistantBuilderEntry struct {
	Section    string
	Subsection string
	Key        string
	Type       config.UploadAssistantValueType
	Value      string
	Values     []string
	Help       string
}

func (e uploadAssistantBuilderEntry) toConfigEntry() config.UploadAssistantEntry {
	entry := config.UploadAssistantEntry{
		Section:    e.Section,
		Subsection: e.Subsection,
		Key:        e.Key,
		Type:       e.Type,
	}
	if e.Type == config.UploadAssistantValueList {
		entry.Values = append([]string(nil), e.Values...)
	} else if e.Type == config.UploadAssistantValueNone {
		entry.Value = ""
	} else {
		entry.Value = e.Value
	}
	return entry
}

func (e uploadAssistantBuilderEntry) DefaultDisplay() string {
	switch e.Type {
	case config.UploadAssistantValueBool:
		if strings.EqualFold(e.Value, "true") {
			return "True"
		}
		return "False"
	case config.UploadAssistantValueNone:
		return "None"
	case config.UploadAssistantValueList:
		quoted := make([]string, 0, len(e.Values))
		for _, v := range e.Values {
			quoted = append(quoted, strconv.Quote(v))
		}
		return "[" + strings.Join(quoted, ", ") + "]"
	default:
		return e.Value
	}
}

func (e uploadAssistantBuilderEntry) ListTextValue() string {
	if len(e.Values) == 0 {
		return ""
	}
	return strings.Join(e.Values, "\n")
}

func (e uploadAssistantBuilderEntry) ValuesJSON() string {
	if len(e.Values) == 0 {
		return "[]"
	}
	var b bytes.Buffer
	b.WriteString("[")
	for i, v := range e.Values {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(strconv.Quote(v))
	}
	b.WriteString("]")
	return b.String()
}

type uploadAssistantBuilderSubsection struct {
	Name        string
	Description string
	Entries     []uploadAssistantBuilderEntry
}

type uploadAssistantBuilderSection struct {
	ID          string
	Label       string
	Description string
	Entries     []uploadAssistantBuilderEntry
	Subsections []uploadAssistantBuilderSubsection
}

var uploadAssistantBuilderSections = loadUploadAssistantBuilderSections()

var uploadAssistantExampleConfigPath = defaultUploadAssistantExampleConfigPath()

func defaultUploadAssistantExampleConfigPath() string {
	rel := filepath.Join("third_party", "upload-assistant", "data", "example-config.py")
	if _, err := os.Stat(rel); err == nil {
		return rel
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		abs := filepath.Join(filepath.Dir(file), "..", "..", rel)
		if _, err := os.Stat(abs); err == nil {
			return abs
		}
	}
	return rel
}

func loadUploadAssistantBuilderSections() []uploadAssistantBuilderSection {
	sections, err := parseUploadAssistantExampleConfig()
	if err != nil {
		log.Printf("upload assistant builder: %v", err)
		return nil
	}
	return sections
}

func parseUploadAssistantExampleConfig() ([]uploadAssistantBuilderSection, error) {
	path := filepath.Join(uploadAssistantBasePath, "data", "example-config.py")
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open example config: %w", err)
	}
	defer file.Close()

	parser := newExampleConfigParser()
	scanner := bufio.NewScanner(file)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := scanner.Text()
		if err := parser.consume(line, lineNo); err != nil {
			return nil, fmt.Errorf("parse example config line %d: %w", lineNo, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan example config: %w", err)
	}
	return transformExampleConfigSections(parser.builderSections()), nil
}

func transformExampleConfigSections(sections []uploadAssistantBuilderSection) []uploadAssistantBuilderSection {
	for i := range sections {
		section := &sections[i]
		if section.Label == "DEFAULT" {
			groupDefaultSection(section)
		}
	}
	return sections
}

func groupDefaultSection(section *uploadAssistantBuilderSection) {
	if len(section.Entries) == 0 {
		return
	}

	type defaultGroup struct {
		name        string
		description string
		match       func(uploadAssistantBuilderEntry) bool
	}

	hasPrefix := func(key string, prefixes ...string) bool {
		key = strings.ToLower(key)
		for _, prefix := range prefixes {
			if strings.HasPrefix(key, prefix) {
				return true
			}
		}
		return false
	}

	contains := func(text string, terms ...string) bool {
		text = strings.ToLower(text)
		for _, term := range terms {
			if strings.Contains(text, term) {
				return true
			}
		}
		return false
	}

	groups := []defaultGroup{
		{
			name:        "Basic preferences",
			description: "Answer core prompts and defaults before configuring services or trackers.",
			match: func(entry uploadAssistantBuilderEntry) bool {
				switch strings.ToLower(entry.Key) {
				case "update_notification",
					"verbose_notification",
					"default_torrent_client",
					"sfx_on_prompt",
					"tracker_pass_checks",
					"use_largest_playlist",
					"keep_images",
					"only_id":
					return true
				}
				return false
			},
		},
		{
			name:        "Metadata & discovery APIs",
			description: "Connect Upload Assistant to TMDB, TVDB, Sonarr, Radarr, and other metadata sources.",
			match: func(entry uploadAssistantBuilderEntry) bool {
				key := strings.ToLower(entry.Key)
				if hasPrefix(key, "img_host", "imgbb", "ptpimg", "lensdump", "ptscreens", "onlyimage", "dalexni", "passtheima", "zipline") {
					return false
				}
				if strings.HasSuffix(key, "_api") || strings.HasSuffix(key, "_token") {
					return true
				}
				if strings.HasSuffix(key, "_url") && (strings.HasPrefix(key, "sonarr_") || strings.HasPrefix(key, "radarr_")) {
					return true
				}
				if hasPrefix(key, "sonarr_", "radarr_", "bluray_") {
					return true
				}
				switch key {
				case "tmdb_api",
					"tvdb_api",
					"tvdb_token",
					"btn_api",
					"use_sonarr",
					"use_radarr",
					"ping_unit3d",
					"get_bluray_info",
					"add_bluray_link",
					"use_bluray_images",
					"bluray_image_size",
					"bluray_score",
					"bluray_single_score",
					"sonarr_url",
					"sonarr_api_key",
					"radarr_url",
					"radarr_api_key":
					return true
				}
				return false
			},
		},
		{
			name:        "Image hosting",
			description: "Choose preferred image hosts and provide their API credentials.",
			match: func(entry uploadAssistantBuilderEntry) bool {
				return hasPrefix(entry.Key, "img_host", "imgbb", "ptpimg", "lensdump", "ptscreens", "onlyimage", "dalexni", "passtheima", "zipline")
			},
		},
		{
			name:        "Screenshots & visuals",
			description: "Control logos, screenshots, tonemapping, and how descriptions are presented.",
			match: func(entry uploadAssistantBuilderEntry) bool {
				key := strings.ToLower(entry.Key)
				if hasPrefix(key, "img_host", "imgbb", "ptpimg", "lensdump", "ptscreens", "onlyimage", "dalexni", "passtheima", "zipline") {
					return false
				}
				if contains(key, "logo", "episode", "screen", "thumb", "thumbnail", "frame", "overlay", "tone", "ffmpeg", "tonemap", "description", "optimize", "tonemapped", "charlimit", "filelimit", "process", "thread", "placebo") {
					return true
				}
				switch key {
				case "algorithm", "desat":
					return true
				}
				return false
			},
		},
		{
			name:        "Automation & clients",
			description: "Decide how Upload Assistant coordinates with torrent clients and local libraries.",
			match: func(entry uploadAssistantBuilderEntry) bool {
				key := strings.ToLower(entry.Key)
				if hasPrefix(key, "emby_") {
					return true
				}
				switch key {
				case "mkbrr",
					"mkbrr_threads",
					"user_overrides",
					"skip_auto_torrent",
					"keep_meta",
					"print_tracker_messages",
					"print_tracker_links":
					return true
				}
				return false
			},
		},
		{
			name:        "Search & request checks",
			description: "Control automated request lookups and duplicate checking before uploading.",
			match: func(entry uploadAssistantBuilderEntry) bool {
				switch strings.ToLower(entry.Key) {
				case "search_requests", "check_predb", "prefer_max_16_torrent":
					return true
				}
				return false
			},
		},
	}

	grouped := make([]uploadAssistantBuilderSubsection, len(groups))
	used := make([]bool, len(groups))
	fallback := uploadAssistantBuilderSubsection{
		Name:        "Additional defaults",
		Description: "Settings that do not yet belong to another guided group.",
	}

	for _, entry := range section.Entries {
		matched := false
		for i, group := range groups {
			if group.match(entry) {
				if !used[i] {
					grouped[i].Name = group.name
					grouped[i].Description = group.description
					used[i] = true
				}
				copy := entry
				copy.Subsection = group.name
				grouped[i].Entries = append(grouped[i].Entries, copy)
				matched = true
				break
			}
		}
		if !matched {
			copy := entry
			copy.Subsection = fallback.Name
			fallback.Entries = append(fallback.Entries, copy)
		}
	}

	section.Entries = nil
	existing := section.Subsections
	section.Subsections = nil
	for i := range groups {
		if !used[i] {
			continue
		}
		section.Subsections = append(section.Subsections, grouped[i])
	}
	if len(fallback.Entries) > 0 {
		section.Subsections = append(section.Subsections, fallback)
	}
	if len(existing) > 0 {
		section.Subsections = append(section.Subsections, existing...)
	}
}

func loadUploadAssistantTrackerAliases() map[string]string {
	path := filepath.Join(uploadAssistantBasePath, "README.md")
	data, err := os.ReadFile(path)
	if err != nil {
		log.Printf("upload assistant builder: read readme: %v", err)
		return nil
	}
	aliases, err := parseUploadAssistantReadmeTrackers(data)
	if err != nil {
		log.Printf("upload assistant builder: parse tracker aliases: %v", err)
		return nil
	}
	return aliases
}

func parseUploadAssistantReadmeTrackers(data []byte) (map[string]string, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	inTable := false
	aliases := make(map[string]string)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !inTable {
			if strings.HasPrefix(line, "## Supported Sites") {
				inTable = true
			}
			continue
		}
		if line == "" {
			if len(aliases) > 0 {
				break
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			break
		}
		if !strings.HasPrefix(line, "|") {
			continue
		}
		if strings.Contains(line, "|-") {
			continue
		}

		cells := strings.Split(line, "|")
		for i := 1; i+1 < len(cells); i += 2 {
			name := strings.TrimSpace(cells[i])
			code := strings.TrimSpace(cells[i+1])
			if name == "" || code == "" {
				continue
			}
			if strings.EqualFold(name, "Name") || strings.EqualFold(code, "Acronym") {
				continue
			}
			normalized := normalizeTrackerCode(name)
			if normalized == "" {
				continue
			}
			aliases[normalized] = strings.ToUpper(code)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan readme: %w", err)
	}
	if len(aliases) == 0 {
		return nil, errors.New("no tracker aliases found")
	}
	return aliases, nil
}

func canonicalTrackerCode(raw string) string {
	normalized := normalizeTrackerCode(raw)
	if normalized == "" {
		return ""
	}
	if aliases := uploadAssistantTrackerAliases; len(aliases) > 0 {
		if code, ok := aliases[normalized]; ok {
			return strings.ToUpper(strings.TrimSpace(code))
		}
	}
	return ""
}

type exampleConfigParser struct {
	sections        []uploadAssistantBuilderSection
	stack           []exampleConfigContext
	pendingComments []string
}

type exampleConfigContext struct {
	kind            string
	sectionIndex    int
	subsectionIndex int
}

func newExampleConfigParser() *exampleConfigParser {
	return &exampleConfigParser{}
}

func (p *exampleConfigParser) builderSections() []uploadAssistantBuilderSection {
	return p.sections
}

func (p *exampleConfigParser) consume(raw string, lineNo int) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if len(p.pendingComments) > 0 {
			p.pendingComments = append(p.pendingComments, "")
		}
		return nil
	}
	if strings.HasPrefix(trimmed, "#") {
		comment := strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
		p.pendingComments = append(p.pendingComments, comment)
		return nil
	}

	cleaned := stripInlineComment(raw)
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" {
		return nil
	}

	for strings.HasPrefix(cleaned, "}") {
		if len(p.stack) > 0 {
			p.stack = p.stack[:len(p.stack)-1]
		}
		cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, "}"))
	}
	if cleaned == "" || cleaned == "," {
		p.pendingComments = nil
		return nil
	}
	if cleaned == "{" || cleaned == "config = {" {
		p.pendingComments = nil
		return nil
	}
	if !strings.HasPrefix(cleaned, "\"") {
		p.pendingComments = nil
		return nil
	}

	key, rest, err := splitKeyAndRest(cleaned)
	if err != nil {
		return err
	}
	if strings.HasPrefix(rest, "{") {
		return p.startDict(key)
	}

	value := strings.TrimSpace(rest)
	if strings.HasSuffix(value, ",") {
		value = strings.TrimSpace(value[:len(value)-1])
	}
	return p.addValue(key, value, lineNo)
}

func (p *exampleConfigParser) startDict(key string) error {
	description := p.takeComments()
	if len(p.stack) == 0 {
		section := uploadAssistantBuilderSection{
			ID:          builderSectionID(key),
			Label:       key,
			Description: description,
		}
		p.sections = append(p.sections, section)
		p.stack = append(p.stack, exampleConfigContext{kind: "section", sectionIndex: len(p.sections) - 1})
		return nil
	}

	ctx := p.stack[len(p.stack)-1]
	switch ctx.kind {
	case "section":
		section := &p.sections[ctx.sectionIndex]
		subsection := uploadAssistantBuilderSubsection{
			Name:        key,
			Description: description,
		}
		section.Subsections = append(section.Subsections, subsection)
		idx := len(section.Subsections) - 1
		p.stack = append(p.stack, exampleConfigContext{kind: "subsection", sectionIndex: ctx.sectionIndex, subsectionIndex: idx})
	case "subsection":
		section := &p.sections[ctx.sectionIndex]
		parent := section.Subsections[ctx.subsectionIndex].Name
		combined := fmt.Sprintf("%s / %s", parent, key)
		subsection := uploadAssistantBuilderSubsection{
			Name:        combined,
			Description: description,
		}
		section.Subsections = append(section.Subsections, subsection)
		idx := len(section.Subsections) - 1
		p.stack = append(p.stack, exampleConfigContext{kind: "subsection", sectionIndex: ctx.sectionIndex, subsectionIndex: idx})
	default:
		return fmt.Errorf("unexpected context for dictionary start")
	}
	return nil
}

func (p *exampleConfigParser) addValue(key, raw string, lineNo int) error {
	if len(p.stack) == 0 {
		return nil
	}
	ctx := p.stack[len(p.stack)-1]
	section := &p.sections[ctx.sectionIndex]
	entry := uploadAssistantBuilderEntry{
		Section: section.Label,
		Key:     key,
		Help:    p.takeComments(),
	}
	if ctx.kind == "subsection" {
		entry.Subsection = section.Subsections[ctx.subsectionIndex].Name
	}

	valueType, value, listValues, err := parseExampleConfigValue(raw)
	if err != nil {
		return fmt.Errorf("parse value %q: %w", key, err)
	}
	entry.Type = valueType
	entry.Value = value
	entry.Values = listValues

	switch ctx.kind {
	case "section":
		section.Entries = append(section.Entries, entry)
	case "subsection":
		subsection := &section.Subsections[ctx.subsectionIndex]
		subsection.Entries = append(subsection.Entries, entry)
	default:
		return fmt.Errorf("unexpected context for value on line %d", lineNo)
	}
	return nil
}

func (p *exampleConfigParser) takeComments() string {
	text := joinCommentLines(p.pendingComments)
	p.pendingComments = nil
	return text
}

func splitKeyAndRest(line string) (string, string, error) {
	if !strings.HasPrefix(line, "\"") {
		return "", "", fmt.Errorf("line does not start with a quoted key: %s", line)
	}
	var builder strings.Builder
	escaped := false
	for i := 1; i < len(line); i++ {
		ch := line[i]
		if escaped {
			builder.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' {
			key := builder.String()
			rest := strings.TrimSpace(line[i+1:])
			if !strings.HasPrefix(rest, ":") {
				return "", "", fmt.Errorf("missing colon after key %q", key)
			}
			rest = strings.TrimSpace(rest[1:])
			return key, rest, nil
		}
		builder.WriteByte(ch)
	}
	return "", "", errors.New("unterminated quoted key")
}

func parseExampleConfigValue(raw string) (config.UploadAssistantValueType, string, []string, error) {
	switch raw {
	case "True", "true":
		return config.UploadAssistantValueBool, "true", nil, nil
	case "False", "false":
		return config.UploadAssistantValueBool, "false", nil, nil
	case "None", "none":
		return config.UploadAssistantValueNone, "", nil, nil
	}
	if strings.HasPrefix(raw, "[") {
		var items []interface{}
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			return config.UploadAssistantValueList, "", nil, fmt.Errorf("parse list: %w", err)
		}
		values := make([]string, 0, len(items))
		for _, item := range items {
			switch v := item.(type) {
			case string:
				values = append(values, v)
			case float64:
				values = append(values, strconv.FormatFloat(v, 'f', -1, 64))
			case bool:
				values = append(values, strconv.FormatBool(v))
			case nil:
				values = append(values, "")
			default:
				values = append(values, fmt.Sprint(v))
			}
		}
		return config.UploadAssistantValueList, "", values, nil
	}
	if strings.HasPrefix(raw, "\"") {
		unquoted, err := strconv.Unquote(raw)
		if err != nil {
			return config.UploadAssistantValueString, raw, nil, fmt.Errorf("unquote string: %w", err)
		}
		return config.UploadAssistantValueString, unquoted, nil, nil
	}
	if _, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return config.UploadAssistantValueInt, raw, nil, nil
	}
	if _, err := strconv.ParseFloat(raw, 64); err == nil {
		return config.UploadAssistantValueFloat, raw, nil, nil
	}
	return config.UploadAssistantValueString, raw, nil, nil
}

func stripInlineComment(line string) string {
	inString := false
	escaped := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' {
			if inString {
				escaped = true
			}
			continue
		}
		if ch == '"' {
			inString = !inString
			continue
		}
		if ch == '#' && !inString {
			return strings.TrimRight(line[:i], " 	")
		}
	}
	return line
}

func joinCommentLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	trimmed := lines
	for len(trimmed) > 0 && strings.TrimSpace(trimmed[len(trimmed)-1]) == "" {
		trimmed = trimmed[:len(trimmed)-1]
	}
	if len(trimmed) == 0 {
		return ""
	}
	var paragraphs []string
	var current []string
	for _, line := range trimmed {
		if strings.TrimSpace(line) == "" {
			if len(current) > 0 {
				paragraphs = append(paragraphs, strings.Join(current, " "))
				current = nil
			}
			continue
		}
		current = append(current, line)
	}
	if len(current) > 0 {
		paragraphs = append(paragraphs, strings.Join(current, " "))
	}
	return strings.Join(paragraphs, "\n\n")
}

func builderSectionID(label string) string {
	lower := strings.ToLower(label)
	var builder strings.Builder
	lastHyphen := false
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			builder.WriteRune(r)
			lastHyphen = false
			continue
		}
		if !lastHyphen {
			builder.WriteRune('-')
			lastHyphen = true
		}
	}
	id := strings.Trim(builder.String(), "-")
	if id == "" {
		return "section"
	}
	return id
}
