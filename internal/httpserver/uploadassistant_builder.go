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

var uploadAssistantExampleConfigPath = filepath.Join("third_party", "upload-assistant", "data", "example-config.py")

func loadUploadAssistantBuilderSections() []uploadAssistantBuilderSection {
	sections, err := parseUploadAssistantExampleConfig()
	if err != nil {
		log.Printf("upload assistant builder: %v", err)
		return nil
	}
	return sections
}

func parseUploadAssistantExampleConfig() ([]uploadAssistantBuilderSection, error) {
	file, err := os.Open(uploadAssistantExampleConfigPath)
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
			return nil, fmt.Errorf("parse %s line %d: %w", uploadAssistantExampleConfigPath, lineNo, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan example config: %w", err)
	}
	return parser.builderSections(), nil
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
