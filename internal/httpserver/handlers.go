package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/dsrtusr88/uplink-go/internal/config"
	"github.com/dsrtusr88/uplink-go/internal/prowlarr"
	"github.com/dsrtusr88/uplink-go/internal/qui"
	"github.com/dsrtusr88/uplink-go/internal/radarr"
	"github.com/dsrtusr88/uplink-go/internal/uploadassistant"
)

type flash struct {
	Kind    string
	Message string
}

type page struct {
	Title    string
	Template string
	Flash    *flash
	Data     any
	Subnav   []subnavItem
}

type subnavItem struct {
	Label  string
	Href   string
	Active bool
}

type progressState struct {
	Total      int     `json:"total"`
	Complete   int     `json:"complete"`
	Pending    int     `json:"pending"`
	Scheduled  int     `json:"scheduled"`
	Percent    float64 `json:"percent"`
	NextRetry  string  `json:"nextRetry,omitempty"`
	ETASeconds int     `json:"etaSeconds,omitempty"`
	ETA        string  `json:"eta,omitempty"`
}

type moviesPageData struct {
	Title                   string
	Movies                  []movieRow
	Message                 string
	AdultCount              int
	MetadataConfigured      bool
	Flash                   *flash
	Progress                progressState
	QueueDepth              int
	RadarrBaseURL           string
	Page                    int
	PerPage                 int
	TotalPages              int
	Total                   int
	RangeStart              int
	RangeEnd                int
	HasNext                 bool
	HasPrev                 bool
	NextPage                int
	PrevPage                int
	PreservedParams         []queryParam
	PerPageParam            string
	ActiveSort              string
	SortLinks               map[string]string
	StatusFilter            string
	SyncPaused              bool
	UploadAssistantEnabled  bool
	UploadAssistantTrackers []string
}

type workStatusPageData struct {
	Title              string
	Message            string
	AdultCount         int
	MetadataConfigured bool
	Progress           progressState
	QueueDepth         int
	SyncPaused         bool
	TrackerReadiness   []trackerStatus
	Flash              *flash
}

type moviesStatusResponse struct {
	Progress                progressState     `json:"progress"`
	QueueDepth              int               `json:"queueDepth"`
	AdultCount              int               `json:"adultCount"`
	MetadataConfigured      bool              `json:"metadataConfigured"`
	Message                 string            `json:"message,omitempty"`
	Error                   string            `json:"error,omitempty"`
	Movies                  []movieRow        `json:"movies"`
	Page                    int               `json:"page"`
	PerPage                 int               `json:"perPage"`
	TotalPages              int               `json:"totalPages"`
	Total                   int               `json:"total"`
	RadarrAvailable         bool              `json:"radarrAvailable"`
	TrackerReadiness        []trackerStatus   `json:"trackerReadiness"`
	RangeStart              int               `json:"rangeStart"`
	RangeEnd                int               `json:"rangeEnd"`
	HasNext                 bool              `json:"hasNext"`
	HasPrev                 bool              `json:"hasPrev"`
	NextPage                int               `json:"nextPage"`
	PrevPage                int               `json:"prevPage"`
	PerPageParam            string            `json:"perPageParam"`
	ActiveSort              string            `json:"activeSort"`
	SortLinks               map[string]string `json:"sortLinks"`
	StatusFilter            string            `json:"statusFilter"`
	SyncPaused              bool              `json:"syncPaused"`
	UploadAssistantEnabled  bool              `json:"uploadAssistantEnabled"`
	UploadAssistantTrackers []string          `json:"uploadAssistantTrackers"`
}

type queryParam struct {
	Key   string
	Value string
}

type uploadAssistantTypeOption struct {
	Value config.UploadAssistantValueType
	Label string
}

type uploadAssistantEntryView struct {
	Index      int
	Section    string
	Subsection string
	Key        string
	Type       config.UploadAssistantValueType
	Value      string
	ListValue  string
}

type uploadAssistantReadyTracker struct {
	Name         string
	QA           trackerStatus
	Availability uploadassistant.Availability
}

type uploadAssistantReadyRow struct {
	Movie        movieRow
	Trackers     []uploadAssistantReadyTracker
	FilePath     string
	RelativePath string
	Notes        []string
}

type uploadAssistantReadyPageData struct {
	Title         string
	Message       string
	Entries       []uploadAssistantReadyRow
	LastScan      string
	NextScan      string
	Trackers      []string
	Jobs          []uploadassistant.JobSnapshot
	HasRunner     bool
	ScanError     string
	RadarrBaseURL string
	Flash         *flash
}

func (s *Server) availableUploadAssistantTrackers() []string {
	trackers := []string{"BHD", "ATH"}
	if s.uaScanner != nil {
		if configured := s.uaScanner.Trackers(); len(configured) > 0 {
			trackers = append([]string(nil), configured...)
		}
	}
	return trackers
}

type settingsPageData struct {
	Title                      string
	RadarrURL                  string
	RadarrKey                  string
	ProwlarrURL                string
	ProwlarrKey                string
	QuiURL                     string
	QuiKey                     string
	QuiClientName              string
	TMDBKey                    string
	TMDBRootCA                 string
	OMDBKey                    string
	IMDbKey                    string
	MediaInfoPath              string
	MediaRoot                  string
	IncludeMonitored           bool
	IncludeMissing             bool
	IncludeExisting            bool
	IncludeUnmonitored         bool
	UploadAssistantEnabled     bool
	UploadAssistantPython      string
	UploadAssistantWorkDir     string
	UploadAssistantEntries     []uploadAssistantEntryView
	UploadAssistantTypes       []uploadAssistantTypeOption
	UploadAssistantNextIdx     int
	UploadAssistantUserArgs    string
	UploadAssistantBuilder     []uploadAssistantBuilderSection
	UploadAssistantBuilderJSON template.JS
	ProwlarrConnected          bool
	ProwlarrMessage            string
	QuiConnected               bool
	QuiMessage                 string
	Flash                      *flash
	ActiveSection              string
}

type prowlarrTrackerSuggestion struct {
	Code           string                 `json:"code"`
	Name           string                 `json:"name"`
	Implementation string                 `json:"implementation"`
	Entries        []prowlarrTrackerEntry `json:"entries"`
}

type prowlarrDownloadClientSuggestion struct {
	Name           string                 `json:"name"`
	Implementation string                 `json:"implementation"`
	Subsection     string                 `json:"subsection"`
	Entries        []prowlarrTrackerEntry `json:"entries"`
}

type prowlarrTrackerEntry struct {
	Section    string   `json:"section"`
	Subsection string   `json:"subsection,omitempty"`
	Key        string   `json:"key"`
	Type       string   `json:"type"`
	Value      string   `json:"value,omitempty"`
	Values     []string `json:"values,omitempty"`
	Default    string   `json:"default"`
	Help       string   `json:"help,omitempty"`
}

type quiInstanceSuggestion struct {
	ID      int                    `json:"id"`
	Name    string                 `json:"name"`
	Host    string                 `json:"host"`
	Entries []prowlarrTrackerEntry `json:"entries"`
	Message string                 `json:"message,omitempty"`
}

const (
	settingsSectionRadarr          = "radarr"
	settingsSectionProwlarr        = "prowlarr"
	settingsSectionQui             = "qui"
	settingsSectionUploadAssistant = "upload-assistant"
	settingsSectionConfigBuilder   = "config-builder"
	settingsSectionUserArgs        = "user-args"
)

func normalizeSettingsSection(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case settingsSectionUploadAssistant, "uploadassistant", "upload_assistant":
		return settingsSectionUploadAssistant
	case settingsSectionConfigBuilder, "configbuilder", "config_builder":
		return settingsSectionConfigBuilder
	case settingsSectionUserArgs, "userargs", "user_args":
		return settingsSectionUserArgs
	case settingsSectionQui:
		return settingsSectionQui
	case settingsSectionProwlarr:
		return settingsSectionProwlarr
	case settingsSectionRadarr:
		return settingsSectionRadarr
	default:
		return settingsSectionRadarr
	}
}

func settingsSubnav(active string) []subnavItem {
	activeSection := normalizeSettingsSection(active)
	sections := []struct {
		label   string
		section string
	}{
		{label: "Radarr Configuration", section: settingsSectionRadarr},
		{label: "Prowlarr", section: settingsSectionProwlarr},
		{label: "Qui", section: settingsSectionQui},
		{label: "Upload Assistant", section: settingsSectionUploadAssistant},
		{label: "Config Builder", section: settingsSectionConfigBuilder},
		{label: "user_args.json", section: settingsSectionUserArgs},
	}

	items := make([]subnavItem, 0, len(sections))
	for _, entry := range sections {
		items = append(items, subnavItem{
			Label:  entry.label,
			Href:   "/settings?section=" + entry.section,
			Active: entry.section == activeSection,
		})
	}
	return items
}

func newSettingsPageData(cfg config.Config, entries []config.UploadAssistantEntry, active string, flash *flash) settingsPageData {
	entryViews := makeUploadAssistantEntryViews(entries)
	nextIdx := len(entryViews)
	return settingsPageData{
		Title:                      "Settings",
		RadarrURL:                  cfg.RadarrURL,
		RadarrKey:                  cfg.RadarrKey,
		ProwlarrURL:                cfg.ProwlarrURL,
		ProwlarrKey:                cfg.ProwlarrKey,
		QuiURL:                     cfg.QuiURL,
		QuiKey:                     cfg.QuiKey,
		QuiClientName:              cfg.QuiClientName,
		TMDBKey:                    cfg.TMDBKey,
		TMDBRootCA:                 cfg.TMDBRootCA,
		OMDBKey:                    cfg.OMDBKey,
		IMDbKey:                    cfg.IMDbKey,
		MediaInfoPath:              cfg.MediaInfoPath,
		MediaRoot:                  cfg.MediaRoot,
		IncludeMonitored:           cfg.IncludeMonitored,
		IncludeMissing:             cfg.IncludeMissing,
		IncludeExisting:            cfg.IncludeExisting,
		IncludeUnmonitored:         cfg.IncludeUnmonitored,
		UploadAssistantEnabled:     cfg.UploadAssistantEnabled,
		UploadAssistantPython:      cfg.UploadAssistantPython,
		UploadAssistantWorkDir:     cfg.UploadAssistantWorkDir,
		UploadAssistantEntries:     entryViews,
		UploadAssistantTypes:       uploadAssistantTypeOptions(),
		UploadAssistantNextIdx:     nextIdx,
		UploadAssistantUserArgs:    cfg.UploadAssistantUserArgs,
		UploadAssistantBuilder:     uploadAssistantBuilderSections,
		UploadAssistantBuilderJSON: template.JS(uploadAssistantBuilderJSON()),
		Flash:                      flash,
		ActiveSection:              normalizeSettingsSection(active),
	}
}

type uploadAssistantBuilderEntryData struct {
	Section        string   `json:"section"`
	Subsection     string   `json:"subsection,omitempty"`
	Key            string   `json:"key"`
	Type           string   `json:"type"`
	TypeLabel      string   `json:"typeLabel"`
	Value          string   `json:"value,omitempty"`
	Values         []string `json:"values,omitempty"`
	DefaultDisplay string   `json:"defaultDisplay"`
	Help           string   `json:"help,omitempty"`
}

type uploadAssistantBuilderSubsectionData struct {
	Name        string                            `json:"name"`
	Description string                            `json:"description,omitempty"`
	Entries     []uploadAssistantBuilderEntryData `json:"entries"`
}

type uploadAssistantBuilderSectionData struct {
	ID          string                                 `json:"id"`
	Label       string                                 `json:"label"`
	Description string                                 `json:"description,omitempty"`
	Entries     []uploadAssistantBuilderEntryData      `json:"entries,omitempty"`
	Subsections []uploadAssistantBuilderSubsectionData `json:"subsections,omitempty"`
}

func makeUploadAssistantBuilderData() []uploadAssistantBuilderSectionData {
	if len(uploadAssistantBuilderSections) == 0 {
		return nil
	}

	makeEntry := func(entry uploadAssistantBuilderEntry) uploadAssistantBuilderEntryData {
		data := uploadAssistantBuilderEntryData{
			Section:        entry.Section,
			Subsection:     entry.Subsection,
			Key:            entry.Key,
			Type:           string(entry.Type),
			TypeLabel:      entry.Type.Label(),
			Value:          entry.Value,
			DefaultDisplay: entry.DefaultDisplay(),
			Help:           entry.Help,
		}
		if len(entry.Values) > 0 {
			data.Values = append([]string(nil), entry.Values...)
		}
		return data
	}

	sections := make([]uploadAssistantBuilderSectionData, 0, len(uploadAssistantBuilderSections))
	for _, section := range uploadAssistantBuilderSections {
		sec := uploadAssistantBuilderSectionData{
			ID:          section.ID,
			Label:       section.Label,
			Description: section.Description,
		}
		if len(section.Entries) > 0 {
			sec.Entries = make([]uploadAssistantBuilderEntryData, 0, len(section.Entries))
			for _, entry := range section.Entries {
				sec.Entries = append(sec.Entries, makeEntry(entry))
			}
		}
		if len(section.Subsections) > 0 {
			sec.Subsections = make([]uploadAssistantBuilderSubsectionData, 0, len(section.Subsections))
			for _, subsection := range section.Subsections {
				sub := uploadAssistantBuilderSubsectionData{
					Name:        subsection.Name,
					Description: subsection.Description,
				}
				if len(subsection.Entries) > 0 {
					sub.Entries = make([]uploadAssistantBuilderEntryData, 0, len(subsection.Entries))
					for _, entry := range subsection.Entries {
						sub.Entries = append(sub.Entries, makeEntry(entry))
					}
				}
				sec.Subsections = append(sec.Subsections, sub)
			}
		}
		sections = append(sections, sec)
	}
	return sections
}

func uploadAssistantBuilderJSON() string {
	data := makeUploadAssistantBuilderData()
	if len(data) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(data)
	if err != nil {
		log.Printf("serialize upload assistant builder sections: %v", err)
		return "[]"
	}
	return string(raw)
}

func (s *Server) handleProwlarrIndexers(w http.ResponseWriter, r *http.Request) {
	client := s.prowlarrClient()
	if client == nil {
		http.Error(w, "Prowlarr is not configured", http.StatusServiceUnavailable)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	indexers, err := client.Indexers(ctx)
	if err != nil {
		http.Error(w, "fetch Prowlarr indexers: "+err.Error(), http.StatusBadGateway)
		return
	}

	suggestions, codes, unmatched := prowlarrSuggestionsFromIndexers(indexers)

	resp := struct {
		Trackers  []prowlarrTrackerSuggestion `json:"trackers"`
		Codes     []string                    `json:"codes"`
		Unmatched []string                    `json:"unmatched"`
	}{
		Trackers:  suggestions,
		Codes:     codes,
		Unmatched: unmatched,
	}

	w.Header().Set("Content-Type", "application/json")
	encoder := json.NewEncoder(w)
	if err := encoder.Encode(resp); err != nil {
		http.Error(w, "encode response: "+err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleProwlarrDownloadClients(w http.ResponseWriter, r *http.Request) {
	client := s.prowlarrClient()
	if client == nil {
		http.Error(w, "Prowlarr is not configured", http.StatusServiceUnavailable)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	downloadClients, err := client.DownloadClients(ctx)
	if err != nil {
		http.Error(w, "fetch Prowlarr download clients: "+err.Error(), http.StatusBadGateway)
		return
	}

	suggestions, unmatched := prowlarrDownloadClientSuggestions(downloadClients)

	resp := struct {
		Clients   []prowlarrDownloadClientSuggestion `json:"clients"`
		Unmatched []string                           `json:"unmatched"`
	}{
		Clients:   suggestions,
		Unmatched: unmatched,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		http.Error(w, "encode response: "+err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleQuiInstances(w http.ResponseWriter, r *http.Request) {
	client := s.quiClient()
	if client == nil {
		http.Error(w, "Qui is not configured", http.StatusServiceUnavailable)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	instances, err := client.Instances(ctx)
	if err != nil {
		http.Error(w, "fetch Qui instances: "+err.Error(), http.StatusBadGateway)
		return
	}

	suggestions := s.buildQuiInstanceSuggestions(ctx, instances)

	resp := struct {
		Instances []quiInstanceSuggestion `json:"instances"`
	}{
		Instances: suggestions,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		http.Error(w, "encode response: "+err.Error(), http.StatusInternalServerError)
	}
}

func prowlarrSuggestionsFromIndexers(indexers []prowlarr.Indexer) ([]prowlarrTrackerSuggestion, []string, []string) {
	section := trackersBuilderSection()
	if section == nil {
		return nil, nil, nil
	}

	fieldSection := *section
	seenCodes := make(map[string]struct{})
	suggestions := make([]prowlarrTrackerSuggestion, 0, len(indexers))
	codes := make([]string, 0)
	unmatched := make([]string, 0)

	for _, idx := range indexers {
		code, subsection := matchProwlarrIndexer(idx, &fieldSection)
		if code == "" || subsection == nil {
			name := strings.TrimSpace(idx.Name)
			if name == "" {
				name = strings.TrimSpace(idx.Implementation)
			}
			if name == "" {
				name = fmt.Sprintf("Indexer %d", idx.ID)
			}
			unmatched = append(unmatched, name)
			continue
		}

		entries := buildProwlarrTrackerEntries(*subsection, idx)
		suggestions = append(suggestions, prowlarrTrackerSuggestion{
			Code:           code,
			Name:           idx.Name,
			Implementation: idx.Implementation,
			Entries:        entries,
		})

		if _, ok := seenCodes[code]; !ok {
			seenCodes[code] = struct{}{}
			codes = append(codes, code)
		}
	}

	sort.Slice(suggestions, func(i, j int) bool {
		if suggestions[i].Code == suggestions[j].Code {
			return strings.ToLower(suggestions[i].Name) < strings.ToLower(suggestions[j].Name)
		}
		return suggestions[i].Code < suggestions[j].Code
	})
	sort.Strings(codes)
	sort.Strings(unmatched)

	return suggestions, codes, unmatched
}

func trackersBuilderSection() *uploadAssistantBuilderSection {
	for i := range uploadAssistantBuilderSections {
		section := &uploadAssistantBuilderSections[i]
		if strings.EqualFold(section.Label, "TRACKERS") {
			return section
		}
	}
	return nil
}

func torrentClientsBuilderSection() *uploadAssistantBuilderSection {
	for i := range uploadAssistantBuilderSections {
		section := &uploadAssistantBuilderSections[i]
		if strings.EqualFold(section.Label, "TORRENT_CLIENTS") {
			return section
		}
	}
	return nil
}

func prowlarrDownloadClientSuggestions(clients []prowlarr.DownloadClient) ([]prowlarrDownloadClientSuggestion, []string) {
	section := torrentClientsBuilderSection()
	if section == nil {
		return nil, nil
	}

	fieldSection := *section
	suggestions := make([]prowlarrDownloadClientSuggestion, 0, len(clients))
	unmatched := make([]string, 0)

	for _, client := range clients {
		if !strings.EqualFold(strings.TrimSpace(client.Protocol), "torrent") {
			continue
		}

		subsectionName, subsection := matchProwlarrDownloadClient(client, &fieldSection)
		if subsection == nil {
			name := strings.TrimSpace(client.Name)
			if name == "" {
				name = strings.TrimSpace(client.Implementation)
			}
			if name == "" {
				name = fmt.Sprintf("Client %d", client.ID)
			}
			unmatched = append(unmatched, name)
			continue
		}

		values := buildProwlarrFieldMap(client.Fields)
		augmentDownloadClientValues(downloadClientKind(client), client, values)

		entries := buildEntriesFromBuilder(*subsection, values)
		if len(entries) == 0 {
			continue
		}

		suggestions = append(suggestions, prowlarrDownloadClientSuggestion{
			Name:           client.Name,
			Implementation: client.Implementation,
			Subsection:     subsectionName,
			Entries:        entries,
		})
	}

	sort.Slice(suggestions, func(i, j int) bool {
		left := strings.ToLower(strings.TrimSpace(suggestions[i].Subsection))
		right := strings.ToLower(strings.TrimSpace(suggestions[j].Subsection))
		if left == right {
			return strings.ToLower(strings.TrimSpace(suggestions[i].Name)) < strings.ToLower(strings.TrimSpace(suggestions[j].Name))
		}
		return left < right
	})
	sort.Strings(unmatched)

	return suggestions, unmatched
}

func matchProwlarrDownloadClient(client prowlarr.DownloadClient, section *uploadAssistantBuilderSection) (string, *uploadAssistantBuilderSubsection) {
	if section == nil {
		return "", nil
	}
	candidates := prowlarrDownloadClientCandidates(client)
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		for i := range section.Subsections {
			name := normalizeTrackerCode(section.Subsections[i].Name)
			if name == candidate {
				return section.Subsections[i].Name, &section.Subsections[i]
			}
		}
	}
	return "", nil
}

func prowlarrDownloadClientCandidates(client prowlarr.DownloadClient) []string {
	seen := make(map[string]struct{})
	add := func(raw string) {
		normalized := normalizeTrackerCode(raw)
		if normalized != "" {
			seen[normalized] = struct{}{}
		}
	}
	add(client.Name)
	add(client.Implementation)
	add(client.ImplementationName)
	add(client.ConfigContract)
	if kind := downloadClientKind(client); kind != "" {
		add(kind)
	}

	out := make([]string, 0, len(seen))
	for candidate := range seen {
		out = append(out, candidate)
	}
	sort.Strings(out)
	return out
}

func downloadClientKind(client prowlarr.DownloadClient) string {
	fields := []string{client.Implementation, client.ImplementationName, client.ConfigContract, client.Name}
	for _, raw := range fields {
		lower := strings.ToLower(strings.TrimSpace(raw))
		switch {
		case lower == "":
			continue
		case strings.Contains(lower, "qbittorrent") || strings.Contains(lower, "qbit"):
			return "qbittorrent"
		case strings.Contains(lower, "rtorrent"):
			return "rtorrent"
		case strings.Contains(lower, "deluge"):
			return "deluge"
		case strings.Contains(lower, "transmission"):
			return "transmission"
		}
	}
	return ""
}

func augmentDownloadClientValues(kind string, client prowlarr.DownloadClient, values map[string]prowlarrFieldValue) {
	normalizedKind := strings.ToLower(strings.TrimSpace(kind))
	switch normalizedKind {
	case "qbittorrent":
		setStringValue(values, "torrent_client", "qbit")
		host := firstNonEmptyValue(values, "host", "hostname", "address", "url", "base_url")
		port := firstNonEmptyValue(values, "port", "web_port")
		useSSL, hasSSL := boolFromValues(values, "use_ssl", "ssl")
		baseURL, derivedPort := deriveQbitURL(host, port, hasSSL && useSSL)
		if baseURL != "" {
			setStringValue(values, "qbit_url", baseURL)
		}
		if derivedPort != "" {
			setStringValue(values, "qbit_port", derivedPort)
		}
		if user := firstNonEmptyValue(values, "username", "user"); user != "" {
			setStringValue(values, "qbit_user", user)
		}
		if pass := firstNonEmptyValue(values, "password", "pass"); pass != "" {
			setStringValue(values, "qbit_pass", pass)
		}
		if category := firstNonEmptyValue(values, "category", "categories"); category != "" {
			setStringValue(values, "qbit_cat", category)
		}
		if tags := firstListValue(values, "tags", "tag"); len(tags) > 0 {
			setListValue(values, "qbit_tag", tags)
		}
		if dir := firstNonEmptyValue(values, "torrent_storage_dir", "download_directory", "completed_directory"); dir != "" {
			setStringValue(values, "torrent_storage_dir", dir)
		}
		if skip, ok := boolFromValues(values, "skip_certificate_validation", "ignore_tls"); ok {
			setStringValue(values, "VERIFY_WEBUI_CERTIFICATE", strings.ToLower(strconv.FormatBool(!skip)))
		} else if verify, ok := boolFromValues(values, "validate_certificate", "verify_certificate"); ok {
			setStringValue(values, "VERIFY_WEBUI_CERTIFICATE", strings.ToLower(strconv.FormatBool(verify)))
		}
	case "rtorrent":
		setStringValue(values, "torrent_client", "rtorrent")
		if url := firstNonEmptyValue(values, "url", "host"); url != "" {
			setStringValue(values, "rtorrent_url", url)
		}
		if label := firstNonEmptyValue(values, "label", "category"); label != "" {
			setStringValue(values, "rtorrent_label", label)
		}
		if dir := firstNonEmptyValue(values, "torrent_storage_dir", "download_directory", "directory"); dir != "" {
			setStringValue(values, "torrent_storage_dir", dir)
		}
	case "deluge":
		setStringValue(values, "torrent_client", "deluge")
		if host := firstNonEmptyValue(values, "host", "hostname", "url"); host != "" {
			setStringValue(values, "deluge_url", host)
		}
		if port := firstNonEmptyValue(values, "port"); port != "" {
			setStringValue(values, "deluge_port", port)
		}
		if user := firstNonEmptyValue(values, "username", "user"); user != "" {
			setStringValue(values, "deluge_user", user)
		}
		if pass := firstNonEmptyValue(values, "password", "pass"); pass != "" {
			setStringValue(values, "deluge_pass", pass)
		}
		if dir := firstNonEmptyValue(values, "torrent_storage_dir", "download_directory", "directory"); dir != "" {
			setStringValue(values, "torrent_storage_dir", dir)
		}
	case "transmission":
		setStringValue(values, "torrent_client", "transmission")
		if proto, ok := boolFromValues(values, "use_ssl", "ssl"); ok {
			if proto {
				setStringValue(values, "transmission_protocol", "https")
			} else {
				setStringValue(values, "transmission_protocol", "http")
			}
		}
		host := firstNonEmptyValue(values, "host", "hostname", "url")
		if host != "" {
			setStringValue(values, "transmission_host", host)
			// Infer protocol if not explicitly provided.
			if _, ok := boolFromValues(values, "use_ssl", "ssl"); !ok {
				trimmed := strings.ToLower(strings.TrimSpace(host))
				if strings.HasPrefix(trimmed, "https") {
					setStringValue(values, "transmission_protocol", "https")
				} else if strings.HasPrefix(trimmed, "http") {
					setStringValue(values, "transmission_protocol", "http")
				}
			}
		}
		if port := firstNonEmptyValue(values, "port"); port != "" {
			setStringValue(values, "transmission_port", port)
		}
		if user := firstNonEmptyValue(values, "username", "user"); user != "" {
			setStringValue(values, "transmission_username", user)
		}
		if pass := firstNonEmptyValue(values, "password", "pass"); pass != "" {
			setStringValue(values, "transmission_password", pass)
		}
		if path := firstNonEmptyValue(values, "url_base", "path", "rpc_path"); path != "" {
			setStringValue(values, "transmission_path", path)
		}
		if dir := firstNonEmptyValue(values, "torrent_storage_dir", "download_directory", "directory"); dir != "" {
			setStringValue(values, "torrent_storage_dir", dir)
		}
	}
}

func firstNonEmptyValue(values map[string]prowlarrFieldValue, keys ...string) string {
	for _, key := range keys {
		normalized := normalizeLookupKey(key)
		if normalized == "" {
			continue
		}
		field, ok := values[normalized]
		if !ok {
			continue
		}
		if v := strings.TrimSpace(field.value); v != "" {
			return v
		}
		for _, candidate := range field.values {
			if trimmed := strings.TrimSpace(candidate); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func firstListValue(values map[string]prowlarrFieldValue, keys ...string) []string {
	for _, key := range keys {
		normalized := normalizeLookupKey(key)
		if normalized == "" {
			continue
		}
		field, ok := values[normalized]
		if !ok {
			continue
		}
		if len(field.values) > 0 {
			out := make([]string, 0, len(field.values))
			for _, v := range field.values {
				if trimmed := strings.TrimSpace(v); trimmed != "" {
					out = append(out, trimmed)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
		if strings.TrimSpace(field.value) != "" {
			if parsed := splitListCandidates(field.value); len(parsed) > 0 {
				return parsed
			}
		}
	}
	return nil
}

func boolFromValues(values map[string]prowlarrFieldValue, keys ...string) (bool, bool) {
	for _, key := range keys {
		normalized := normalizeLookupKey(key)
		if normalized == "" {
			continue
		}
		field, ok := values[normalized]
		if !ok {
			continue
		}
		if parsed, ok := parseBoolString(field.value); ok {
			return parsed, true
		}
		for _, candidate := range field.values {
			if parsed, ok := parseBoolString(candidate); ok {
				return parsed, true
			}
		}
	}
	return false, false
}

func parseBoolString(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes", "on", "y":
		return true, true
	case "false", "0", "no", "off", "n":
		return false, true
	default:
		return false, false
	}
}

func setStringValue(values map[string]prowlarrFieldValue, key string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	if values == nil {
		return
	}
	normalized := normalizeLookupKey(key)
	if normalized == "" {
		return
	}
	entry := prowlarrFieldValue{value: value}
	values[normalized] = entry
	collapsed := strings.ReplaceAll(normalized, "_", "")
	if collapsed != normalized {
		values[collapsed] = entry
	}
}

func setListValue(values map[string]prowlarrFieldValue, key string, list []string) {
	if values == nil {
		return
	}
	normalized := normalizeLookupKey(key)
	if normalized == "" {
		return
	}
	cleaned := make([]string, 0, len(list))
	for _, item := range list {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return
	}
	entry := prowlarrFieldValue{values: cleaned}
	values[normalized] = entry
	collapsed := strings.ReplaceAll(normalized, "_", "")
	if collapsed != normalized {
		values[collapsed] = entry
	}
}

func deriveQbitURL(host string, port string, useSSL bool) (string, string) {
	host = strings.TrimSpace(host)
	port = strings.TrimSpace(port)
	if host == "" {
		return "", port
	}

	raw := host
	lower := strings.ToLower(host)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		scheme := "http"
		if useSSL {
			scheme = "https"
		}
		raw = scheme + "://" + host
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return strings.TrimRight(raw, "/"), port
	}

	scheme := parsed.Scheme
	if useSSL {
		scheme = "https"
	} else if scheme == "" {
		scheme = "http"
	}
	hostname := parsed.Hostname()
	parsedPort := parsed.Port()
	if port == "" {
		port = parsedPort
	}
	if port == "" {
		switch scheme {
		case "https":
			port = "443"
		case "http":
			port = "80"
		}
	}
	path := strings.TrimRight(parsed.Path, "/")
	base := scheme + "://" + hostname
	if path != "" {
		base += path
	}
	return strings.TrimRight(base, "/"), port
}

func normalizeLookupKey(raw string) string {
	normalized := normalizeProwlarrFieldName(raw)
	if normalized != "" {
		return normalized
	}
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	trimmed = strings.ReplaceAll(trimmed, "-", "_")
	trimmed = strings.ReplaceAll(trimmed, ".", "_")
	trimmed = strings.ReplaceAll(trimmed, " ", "_")
	for strings.Contains(trimmed, "__") {
		trimmed = strings.ReplaceAll(trimmed, "__", "_")
	}
	return strings.Trim(trimmed, "_")
}

func qbittorrentBuilderSubsection() *uploadAssistantBuilderSubsection {
	section := torrentClientsBuilderSection()
	if section == nil {
		return nil
	}
	for i := range section.Subsections {
		name := strings.ToLower(strings.TrimSpace(section.Subsections[i].Name))
		switch name {
		case "qbittorrent", "qbit", "qbt", "q-bittorrent":
			return &section.Subsections[i]
		}
	}
	return nil
}

func (s *Server) buildQuiInstanceSuggestions(ctx context.Context, instances []qui.Instance) []quiInstanceSuggestion {
	if len(instances) == 0 {
		return nil
	}

	qb := qbittorrentBuilderSubsection()
	suggestions := make([]quiInstanceSuggestion, 0, len(instances))
	for _, instance := range instances {
		suggestion := quiInstanceSuggestion{
			ID:   instance.ID,
			Name: strings.TrimSpace(instance.Name),
			Host: strings.TrimSpace(instance.Host),
		}

		if qb == nil {
			suggestion.Message = "Add a TORRENT_CLIENTS.qbittorrent section to example-config.py to enable suggestions."
			suggestions = append(suggestions, suggestion)
			continue
		}

		proxyURL, warn := s.ensureQuiClientKey(ctx, instance)
		if warn != "" {
			suggestion.Message = warn
		}
		if proxyURL != "" {
			values := make(map[string]prowlarrFieldValue)
			setStringValue(values, "qui_proxy_url", proxyURL)
			entries := buildEntriesFromBuilder(*qb, values)
			if len(entries) > 0 {
				suggestion.Entries = entries
			} else if suggestion.Message == "" {
				suggestion.Message = "No matching fields found in example-config.py."
			}
		} else if suggestion.Message == "" {
			suggestion.Message = "Unable to determine Qui proxy URL."
		}

		suggestions = append(suggestions, suggestion)
	}

	sort.Slice(suggestions, func(i, j int) bool {
		left := strings.ToLower(suggestions[i].Name)
		right := strings.ToLower(suggestions[j].Name)
		if left == right {
			return suggestions[i].ID < suggestions[j].ID
		}
		return left < right
	})

	return suggestions
}

func matchProwlarrIndexer(idx prowlarr.Indexer, section *uploadAssistantBuilderSection) (string, *uploadAssistantBuilderSubsection) {
	if section == nil {
		return "", nil
	}
	candidates := prowlarrCandidateCodes(idx)
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		for i := range section.Subsections {
			name := strings.ToUpper(strings.TrimSpace(section.Subsections[i].Name))
			if name == candidate {
				return name, &section.Subsections[i]
			}
		}
	}
	return "", nil
}

func prowlarrCandidateCodes(idx prowlarr.Indexer) []string {
	seen := make(map[string]struct{})
	add := func(raw string) {
		normalized := normalizeTrackerCode(raw)
		if normalized != "" {
			seen[normalized] = struct{}{}
		}
		if abbrev := trackerAbbreviation(raw); abbrev != "" {
			seen[abbrev] = struct{}{}
		}
		if initials := trackerInitials(raw); initials != "" {
			seen[initials] = struct{}{}
		}
	}
	add(idx.Name)
	add(idx.Implementation)
	add(idx.ImplementationName)
	add(idx.AppProfileName)

	out := make([]string, 0, len(seen))
	for code := range seen {
		out = append(out, code)
	}
	sort.Strings(out)
	return out
}

func normalizeTrackerCode(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

func trackerAbbreviation(raw string) string {
	var b strings.Builder
	for i, r := range raw {
		if unicode.IsUpper(r) {
			b.WriteRune(r)
			continue
		}
		if i == 0 && unicode.IsLetter(r) {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	if b.Len() >= 2 {
		return b.String()
	}
	return ""
}

func trackerInitials(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	word := false
	for _, r := range raw {
		if unicode.IsLetter(r) {
			if !word {
				b.WriteRune(unicode.ToUpper(r))
				word = true
			}
			continue
		}
		if unicode.IsDigit(r) {
			if !word {
				b.WriteRune(r)
				word = true
			}
			continue
		}
		word = false
	}
	if b.Len() >= 2 {
		return b.String()
	}
	return ""
}

type prowlarrFieldValue struct {
	value  string
	values []string
}

func buildProwlarrTrackerEntries(subsection uploadAssistantBuilderSubsection, idx prowlarr.Indexer) []prowlarrTrackerEntry {
	values := buildProwlarrFieldMap(idx.Fields)
	return buildEntriesFromBuilder(subsection, values)
}

func buildEntriesFromBuilder(subsection uploadAssistantBuilderSubsection, values map[string]prowlarrFieldValue) []prowlarrTrackerEntry {
	entries := make([]prowlarrTrackerEntry, 0, len(subsection.Entries))

	for _, builderEntry := range subsection.Entries {
		key := strings.ToLower(strings.TrimSpace(builderEntry.Key))
		if key == "" {
			continue
		}
		field, ok := values[key]
		if !ok {
			collapsed := strings.ReplaceAll(key, "_", "")
			field, ok = values[collapsed]
			if !ok {
				continue
			}
		}

		entry := prowlarrTrackerEntry{
			Section:    builderEntry.Section,
			Subsection: builderEntry.Subsection,
			Key:        builderEntry.Key,
			Type:       string(builderEntry.Type),
			Default:    builderEntry.DefaultDisplay(),
			Help:       builderEntry.Help,
		}

		switch builderEntry.Type {
		case config.UploadAssistantValueList:
			vals := field.values
			if len(vals) == 0 && field.value != "" {
				vals = splitListCandidates(field.value)
			}
			if len(vals) == 0 {
				continue
			}
			entry.Values = vals
		case config.UploadAssistantValueNone:
			continue
		default:
			if strings.TrimSpace(field.value) == "" {
				continue
			}
			entry.Value = strings.TrimSpace(field.value)
		}

		entries = append(entries, entry)
	}

	return entries
}

func splitListCandidates(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if strings.Contains(raw, "\n") {
		parts := strings.Split(raw, "\n")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	}
	if strings.Contains(raw, ",") {
		parts := strings.Split(raw, ",")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	}
	return []string{raw}
}

func buildProwlarrFieldMap(fields []prowlarr.Field) map[string]prowlarrFieldValue {
	values := make(map[string]prowlarrFieldValue)
	for _, field := range fields {
		key := normalizeProwlarrFieldName(field.Name)
		if key == "" {
			continue
		}
		value := strings.TrimSpace(field.StringValue())
		list := field.StringSlice()
		cleaned := make([]string, 0, len(list))
		for _, item := range list {
			trimmed := strings.TrimSpace(item)
			if trimmed != "" {
				cleaned = append(cleaned, trimmed)
			}
		}
		if value == "" && len(cleaned) == 0 {
			continue
		}
		stored := prowlarrFieldValue{value: value, values: cleaned}
		values[key] = stored
		collapsed := strings.ReplaceAll(key, "_", "")
		if collapsed != key {
			values[collapsed] = stored
		}
	}
	return values
}

func normalizeProwlarrFieldName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	lastUnderscore := false
	for _, r := range raw {
		switch {
		case unicode.IsUpper(r):
			if b.Len() > 0 && !lastUnderscore {
				b.WriteRune('_')
			}
			b.WriteRune(unicode.ToLower(r))
			lastUnderscore = false
		case unicode.IsLower(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastUnderscore = false
		default:
			if !lastUnderscore {
				b.WriteRune('_')
				lastUnderscore = true
			}
		}
	}
	out := b.String()
	out = strings.Trim(out, "_")
	for strings.Contains(out, "__") {
		out = strings.ReplaceAll(out, "__", "_")
	}
	return out
}

func makeUploadAssistantEntryViews(entries []config.UploadAssistantEntry) []uploadAssistantEntryView {
	if len(entries) == 0 {
		return []uploadAssistantEntryView{{
			Index: 0,
			Type:  config.UploadAssistantValueString,
		}}
	}
	views := make([]uploadAssistantEntryView, 0, len(entries))
	for idx, entry := range entries {
		listValue := ""
		if len(entry.Values) > 0 {
			listValue = strings.Join(entry.Values, "\n")
		}
		entryType := entry.Type
		if !entryType.Valid() {
			entryType = config.UploadAssistantValueString
		}
		views = append(views, uploadAssistantEntryView{
			Index:      idx,
			Section:    entry.Section,
			Subsection: entry.Subsection,
			Key:        entry.Key,
			Type:       entryType,
			Value:      entry.Value,
			ListValue:  listValue,
		})
	}
	return views
}

func trackerStatusesByName(row movieRow) map[string]trackerStatus {
	statuses := make(map[string]trackerStatus)
	add := func(status trackerStatus, fallback string) {
		code := strings.TrimSpace(status.Tracker)
		if code == "" {
			code = fallback
		}
		code = strings.ToUpper(code)
		if code == "" {
			return
		}
		status.Tracker = code
		statuses[code] = status
	}
	add(row.BHD, "BHD")
	add(row.ATH, "ATH")
	return statuses
}

func formatScanTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("Jan 2 15:04")
}

func buildUploadAssistantReadyRows(rows []movieRow, trackers []string, scan map[int][]uploadassistant.Availability) []uploadAssistantReadyRow {
	if len(rows) == 0 || len(trackers) == 0 {
		return nil
	}
	normalized := make([]string, 0, len(trackers))
	for _, tracker := range trackers {
		tracker = strings.ToUpper(strings.TrimSpace(tracker))
		if tracker == "" {
			continue
		}
		normalized = append(normalized, tracker)
	}
	if len(normalized) == 0 {
		return nil
	}

	ready := make([]uploadAssistantReadyRow, 0, len(rows))
	for _, row := range rows {
		if row.RawMovie == nil {
			continue
		}
		if !row.HasFile {
			continue
		}
		if row.Pending || row.Scheduled {
			continue
		}

		statuses := trackerStatusesByName(row)
		availabilityByTracker := make(map[string]uploadassistant.Availability)
		if entries, ok := scan[row.ID]; ok {
			for _, avail := range entries {
				code := strings.ToUpper(strings.TrimSpace(avail.Tracker))
				if code == "" {
					continue
				}
				avail.Tracker = code
				availabilityByTracker[code] = avail
			}
		}

		trackersReady := make([]uploadAssistantReadyTracker, 0, len(normalized))
		notes := append([]string(nil), row.Warnings...)

		for _, tracker := range normalized {
			qa, ok := statuses[tracker]
			if !ok {
				qa = trackerStatus{Tracker: tracker, Status: trackerStatusUnknown}
			}
			if qa.Status == trackerStatusFail {
				continue
			}
			avail := availabilityByTracker[tracker]
			if avail.Tracker == "" {
				avail.Tracker = tracker
			}
			if avail.Status == uploadassistant.AvailabilityExistsBetter {
				notes = append(notes, fmt.Sprintf("%s already lists an equal or better release.", tracker))
				continue
			}
			trackersReady = append(trackersReady, uploadAssistantReadyTracker{
				Name:         tracker,
				QA:           qa,
				Availability: avail,
			})
		}

		if len(trackersReady) == 0 {
			continue
		}

		ready = append(ready, uploadAssistantReadyRow{
			Movie:        row,
			Trackers:     trackersReady,
			FilePath:     row.FilePath,
			RelativePath: row.Relative,
			Notes:        notes,
		})
	}

	sort.SliceStable(ready, func(i, j int) bool {
		left := strings.ToLower(strings.TrimSpace(ready[i].Movie.Title))
		right := strings.ToLower(strings.TrimSpace(ready[j].Movie.Title))
		if left == right {
			return ready[i].Movie.Year < ready[j].Movie.Year
		}
		return left < right
	})

	return ready
}

func uploadAssistantTypeOptions() []uploadAssistantTypeOption {
	types := config.UploadAssistantValueTypes()
	options := make([]uploadAssistantTypeOption, 0, len(types))
	for _, t := range types {
		options = append(options, uploadAssistantTypeOption{Value: t, Label: t.Label()})
	}
	return options
}

func parseUploadAssistantEntries(form url.Values) ([]config.UploadAssistantEntry, error) {
	const (
		prefix        = "ua_entry_"
		sectionSuffix = "_section"
	)
	indexes := make([]int, 0)
	seen := make(map[int]struct{})
	for key := range form {
		if !strings.HasPrefix(key, prefix) || !strings.HasSuffix(key, sectionSuffix) {
			continue
		}
		trimmed := strings.TrimSuffix(strings.TrimPrefix(key, prefix), sectionSuffix)
		idx, err := strconv.Atoi(trimmed)
		if err != nil {
			continue
		}
		if _, ok := seen[idx]; ok {
			continue
		}
		seen[idx] = struct{}{}
		indexes = append(indexes, idx)
	}
	sort.Ints(indexes)

	entries := make([]config.UploadAssistantEntry, 0, len(indexes))
	for _, idx := range indexes {
		base := fmt.Sprintf("ua_entry_%d_", idx)
		section := strings.TrimSpace(form.Get(base + "section"))
		subsection := strings.TrimSpace(form.Get(base + "subsection"))
		key := strings.TrimSpace(form.Get(base + "key"))
		typeRaw := strings.TrimSpace(form.Get(base + "type"))
		value := strings.TrimSpace(form.Get(base + "value"))
		listRaw := form.Get(base + "list")

		if section == "" && subsection == "" && key == "" && typeRaw == "" && value == "" && strings.TrimSpace(listRaw) == "" {
			continue
		}

		entryType := config.UploadAssistantValueType(typeRaw)
		if typeRaw == "" {
			entryType = config.UploadAssistantValueString
		}
		if !entryType.Valid() {
			return nil, fmt.Errorf("unknown Upload Assistant value type %q", typeRaw)
		}

		entry := config.UploadAssistantEntry{
			Section:    section,
			Subsection: subsection,
			Key:        key,
			Type:       entryType,
		}

		switch entryType {
		case config.UploadAssistantValueList:
			normalized := strings.ReplaceAll(listRaw, "\r\n", "\n")
			normalized = strings.ReplaceAll(normalized, "\r", "\n")
			normalized = strings.TrimRight(normalized, "\n")
			if normalized == "" {
				entry.Values = []string{}
			} else {
				entry.Values = strings.Split(normalized, "\n")
			}
		case config.UploadAssistantValueNone:
			entry.Value = ""
		default:
			entry.Value = value
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

func (s *Server) render(w http.ResponseWriter, p page) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return s.templates.Render(w, p)
}

// -- Dashboard --

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ok, msg := s.testRadarr(r.Context(), false)
	prowlarrOK, prowlarrMsg := s.testProwlarr(r.Context(), false)
	mediaInfoReady, mediaInfoMsg := s.mediaInfoStatus()

	d := struct {
		Title              string
		RadarrConnected    bool
		RadarrMessage      string
		ProwlarrConnected  bool
		ProwlarrMessage    string
		MetadataConfigured bool
		MediaInfoReady     bool
		MediaInfoMessage   string
		Flash              *flash
	}{
		Title:              "Dashboard",
		RadarrConnected:    ok,
		RadarrMessage:      msg,
		ProwlarrConnected:  prowlarrOK,
		ProwlarrMessage:    prowlarrMsg,
		MetadataConfigured: s.analyzer() != nil,
		MediaInfoReady:     mediaInfoReady,
		MediaInfoMessage:   mediaInfoMsg,
	}

	renderErr := s.render(w, page{Title: d.Title, Template: "dashboard.content", Flash: d.Flash, Data: d})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}

// -- Movies --

func (s *Server) handleMovies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pageNum := parsePositiveInt(q.Get("page"), 1)
	sortKey := normalizeSortKey(q.Get("sort"))
	statusFilter := normalizeStatusFilter(q.Get("status"))
	perPageParam := "per_page"
	perPageRaw := q.Get("per_page")
	if perPageRaw == "" {
		perPageRaw = q.Get("pageSize")
		if perPageRaw != "" {
			perPageParam = "pageSize"
		}
	}
	perPage := clampPerPage(parsePositiveInt(perPageRaw, defaultMoviesPerPage))

	ctx, cancel := context.WithTimeout(r.Context(), radarrMoviesRequestTimeout)
	defer cancel()

	collection, err := s.collectMovies(ctx)
	filteredRows := filterMovieRows(collection.Rows, statusFilter)
	sortedRows := sortMovieRows(filteredRows, sortKey)
	rows, currentPage, totalPages := paginateMovies(sortedRows, pageNum, perPage)
	total := len(sortedRows)
	rangeStart, rangeEnd := paginationRange(currentPage, perPage, len(rows), total)
	hasPrev := totalPages > 0 && currentPage > 1
	hasNext := totalPages > 0 && currentPage < totalPages
	prevPage := currentPage
	nextPage := currentPage
	if hasPrev {
		prevPage = currentPage - 1
	}
	if hasNext {
		nextPage = currentPage + 1
	}
	preserved := preservedQueryParams(q)
	sortLinks := buildSortLinks(q, perPageParam, perPage)

	statusCode := http.StatusOK
	if err != nil {
		if errors.Is(err, errRadarrUnavailable) {
			statusCode = http.StatusServiceUnavailable
		} else {
			statusCode = http.StatusBadGateway
		}
		if collection.Message == "" {
			collection.Message = "Failed to load library status."
		}
	}

	d := moviesPageData{
		Title:                   "Library",
		Movies:                  rows,
		Message:                 collection.Message,
		AdultCount:              collection.AdultCount,
		MetadataConfigured:      collection.MetadataConfigured,
		Progress:                collection.Progress,
		QueueDepth:              collection.QueueDepth,
		RadarrBaseURL:           collection.RadarrBaseURL,
		Page:                    currentPage,
		PerPage:                 perPage,
		TotalPages:              totalPages,
		Total:                   total,
		RangeStart:              rangeStart,
		RangeEnd:                rangeEnd,
		HasNext:                 hasNext,
		HasPrev:                 hasPrev,
		NextPage:                nextPage,
		PrevPage:                prevPage,
		PreservedParams:         preserved,
		PerPageParam:            perPageParam,
		ActiveSort:              sortKey,
		SortLinks:               sortLinks,
		StatusFilter:            statusFilter,
		SyncPaused:              s.isLibrarySyncPaused(),
		UploadAssistantEnabled:  collection.UploadAssistantEnabled,
		UploadAssistantTrackers: collection.UploadAssistantTrackers,
	}

	if statusCode != http.StatusOK {
		w.WriteHeader(statusCode)
	}

	renderErr := s.render(w, page{Title: d.Title, Template: "movies.content", Flash: d.Flash, Data: d})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleUploadAssistantReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), radarrMoviesRequestTimeout)
	defer cancel()

	collection, err := s.collectMovies(ctx)

	statusCode := http.StatusOK
	if err != nil {
		if errors.Is(err, errRadarrUnavailable) {
			statusCode = http.StatusServiceUnavailable
		} else {
			statusCode = http.StatusBadGateway
		}
		if collection.Message == "" {
			collection.Message = "Failed to load library status."
		}
	}

	trackers := s.availableUploadAssistantTrackers()

	movies := make([]radarr.Movie, 0, len(collection.Rows))
	for _, row := range collection.Rows {
		if row.RawMovie == nil {
			continue
		}
		movies = append(movies, *row.RawMovie)
	}

	scanResults := make(map[int][]uploadassistant.Availability)
	var scanErr error
	if s.uaScanner != nil && len(movies) > 0 {
		scanResults, scanErr = s.uaScanner.Scan(ctx, movies, false)
	}

	readyRows := buildUploadAssistantReadyRows(collection.Rows, trackers, scanResults)

	jobs := []uploadassistant.JobSnapshot{}
	if s.uaRunner != nil {
		jobs = s.uaRunner.Jobs()
	}

	data := uploadAssistantReadyPageData{
		Title:         "Library ready for UA",
		Message:       collection.Message,
		Entries:       readyRows,
		Trackers:      trackers,
		Jobs:          jobs,
		HasRunner:     s.configCopy().UploadAssistantEnabled,
		RadarrBaseURL: collection.RadarrBaseURL,
	}
	if scanErr != nil {
		data.ScanError = scanErr.Error()
	}
	if s.uaScanner != nil {
		if last := s.uaScanner.LastRun(); !last.IsZero() {
			data.LastScan = formatScanTime(last)
		}
		if next := s.uaScanner.NextAllowed(); !next.IsZero() {
			data.NextScan = formatScanTime(next)
		}
	}
	if len(data.Entries) == 0 && data.Message == "" {
		data.Message = "No tracker-ready titles detected yet."
	}

	if statusCode != http.StatusOK {
		w.WriteHeader(statusCode)
	}

	renderErr := s.render(w, page{Title: data.Title, Template: "uaready.content", Flash: data.Flash, Data: data})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleUploadAssistantReadyScan(w http.ResponseWriter, r *http.Request) {
	if s.uaScanner == nil {
		http.Error(w, "upload assistant scanner unavailable", http.StatusServiceUnavailable)
		return
	}

	force := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("force")), "1") || strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("force")), "true")
	if !force {
		if next := s.uaScanner.NextAllowed(); !next.IsZero() {
			if remaining := time.Until(next); remaining > 0 {
				retryAfter := int(remaining.Seconds())
				if retryAfter < 1 {
					retryAfter = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				http.Error(w, fmt.Sprintf("Last scan ran recently. Try again around %s.", next.Local().Format("15:04")), http.StatusTooManyRequests)
				return
			}
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), radarrMoviesRequestTimeout)
	defer cancel()

	collection, err := s.collectMovies(ctx)
	if err != nil && len(collection.Rows) == 0 {
		http.Error(w, "failed to load library", http.StatusBadGateway)
		return
	}

	movies := make([]radarr.Movie, 0, len(collection.Rows))
	for _, row := range collection.Rows {
		if row.RawMovie == nil {
			continue
		}
		movies = append(movies, *row.RawMovie)
	}

	if len(movies) == 0 {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "count": 0})
		return
	}

	if _, err := s.uaScanner.Scan(ctx, movies, true); err != nil {
		http.Error(w, fmt.Sprintf("scan failed: %v", err), http.StatusBadGateway)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "count": len(movies)})
}

func (s *Server) handleUploadAssistantJobStart(w http.ResponseWriter, r *http.Request) {
	if s.uaRunner == nil {
		http.Error(w, "upload assistant runner unavailable", http.StatusServiceUnavailable)
		return
	}

	cfg := s.configCopy()
	if !cfg.UploadAssistantEnabled {
		http.Error(w, "upload assistant is disabled", http.StatusConflict)
		return
	}

	var req struct {
		MovieID int    `json:"movieId"`
		Tracker string `json:"tracker"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}
	if req.MovieID <= 0 {
		http.Error(w, "movieId is required", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), radarrMoviesRequestTimeout)
	defer cancel()

	collection, err := s.collectMovies(ctx)
	if err != nil && len(collection.Rows) == 0 {
		http.Error(w, "failed to load library", http.StatusBadGateway)
		return
	}

	var target *movieRow
	for idx := range collection.Rows {
		if collection.Rows[idx].ID == req.MovieID {
			target = &collection.Rows[idx]
			break
		}
	}
	if target == nil || target.RawMovie == nil {
		http.Error(w, "movie not found", http.StatusNotFound)
		return
	}

	path := strings.TrimSpace(target.FilePath)
	if path == "" {
		path = strings.TrimSpace(target.RawMovie.MovieFile.Path)
	}
	if path == "" && strings.TrimSpace(target.Relative) != "" {
		root := strings.TrimSpace(cfg.MediaRoot)
		if root != "" {
			path = filepath.Join(root, target.Relative)
		}
	}
	if strings.TrimSpace(path) == "" {
		http.Error(w, "movie path unavailable", http.StatusUnprocessableEntity)
		return
	}

	tracker := strings.ToLower(strings.TrimSpace(req.Tracker))
	args := []string{}
	if tracker != "" {
		args = append(args, "--trackers", tracker)
	}

	job, err := s.uaRunner.Start(r.Context(), path, args)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to start upload assistant: %v", err), http.StatusBadGateway)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":      job.ID(),
		"status":  job.Status(),
		"path":    path,
		"tracker": tracker,
	})
}

func (s *Server) handleUploadAssistantJobRoutes(w http.ResponseWriter, r *http.Request) {
	if s.uaRunner == nil {
		http.Error(w, "upload assistant runner unavailable", http.StatusServiceUnavailable)
		return
	}

	const prefix = "/api/upload-assistant/jobs/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.NotFound(w, r)
		return
	}

	suffix := strings.TrimPrefix(r.URL.Path, prefix)
	if suffix == "" {
		http.NotFound(w, r)
		return
	}
	parts := strings.Split(suffix, "/")
	id := strings.TrimSpace(parts[0])
	if id == "" {
		http.NotFound(w, r)
		return
	}

	job, ok := s.uaRunner.Job(id)
	if !ok {
		http.Error(w, "job not found", http.StatusNotFound)
		return
	}

	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"job":  job.Snapshot(),
				"logs": job.Logs(),
			})
		case http.MethodDelete:
			job.Cancel()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "canceled"})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	action := strings.TrimSpace(parts[1])
	switch action {
	case "input":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.handleUploadAssistantJobInput(w, r, job)
	case "stream":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.handleUploadAssistantJobStream(w, r, job)
	case "cancel":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		job.Cancel()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "canceled"})
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleUploadAssistantJobInput(w http.ResponseWriter, r *http.Request, job *uploadassistant.Job) {
	var req struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		http.Error(w, "message is required", http.StatusBadRequest)
		return
	}
	if err := job.Write(message); err != nil {
		http.Error(w, fmt.Sprintf("failed to send input: %v", err), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
}

func (s *Server) handleUploadAssistantJobStream(w http.ResponseWriter, r *http.Request, job *uploadassistant.Job) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	events := job.Subscribe()
	defer job.Unsubscribe(events)

	ctx := r.Context()
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()

	_, _ = fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()

	for {
		select {
		case <-ctx.Done():
			return
		case evt, ok := <-events:
			if !ok {
				return
			}
			payload, _ := json.Marshal(evt)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
			flusher.Flush()
		case <-keepAlive.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleWorkStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), radarrMoviesRequestTimeout)
	defer cancel()

	collection, err := s.collectMovies(ctx)

	statusCode := http.StatusOK
	if err != nil {
		if errors.Is(err, errRadarrUnavailable) {
			statusCode = http.StatusServiceUnavailable
		} else {
			statusCode = http.StatusBadGateway
		}
		if collection.Message == "" {
			collection.Message = "Failed to load library status."
		}
	}

	d := workStatusPageData{
		Title:              "Work Status",
		Message:            collection.Message,
		AdultCount:         collection.AdultCount,
		MetadataConfigured: collection.MetadataConfigured,
		Progress:           collection.Progress,
		QueueDepth:         collection.QueueDepth,
		SyncPaused:         s.isLibrarySyncPaused(),
		TrackerReadiness:   collection.TrackerReadiness,
	}

	if statusCode != http.StatusOK {
		w.WriteHeader(statusCode)
	}

	renderErr := s.render(w, page{Title: d.Title, Template: "workstatus.content", Flash: d.Flash, Data: d})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleMoviesStatus(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pageNum := parsePositiveInt(q.Get("page"), 1)
	sortKey := normalizeSortKey(q.Get("sort"))
	statusFilter := normalizeStatusFilter(q.Get("status"))
	perPageParam := "per_page"
	perPageRaw := q.Get("per_page")
	if perPageRaw == "" {
		perPageRaw = q.Get("pageSize")
		if perPageRaw != "" {
			perPageParam = "pageSize"
		}
	}
	perPage := clampPerPage(parsePositiveInt(perPageRaw, defaultMoviesPerPage))

	ctx, cancel := context.WithTimeout(r.Context(), radarrMoviesRequestTimeout)
	defer cancel()

	collection, err := s.collectMovies(ctx)
	filteredRows := filterMovieRows(collection.Rows, statusFilter)
	sortedRows := sortMovieRows(filteredRows, sortKey)
	rows, currentPage, totalPages := paginateMovies(sortedRows, pageNum, perPage)
	total := len(sortedRows)
	rangeStart, rangeEnd := paginationRange(currentPage, perPage, len(rows), total)
	hasPrev := totalPages > 0 && currentPage > 1
	hasNext := totalPages > 0 && currentPage < totalPages
	prevPage := currentPage
	nextPage := currentPage
	if hasPrev {
		prevPage = currentPage - 1
	}
	if hasNext {
		nextPage = currentPage + 1
	}

	statusCode := http.StatusOK
	apiErr := ""
	if err != nil {
		if errors.Is(err, errRadarrUnavailable) {
			statusCode = http.StatusServiceUnavailable
		} else {
			statusCode = http.StatusBadGateway
		}
		apiErr = collection.Message
		if apiErr == "" {
			apiErr = "Failed to load movie status"
		}
	}

	resp := moviesStatusResponse{
		Progress:                collection.Progress,
		QueueDepth:              collection.QueueDepth,
		AdultCount:              collection.AdultCount,
		MetadataConfigured:      collection.MetadataConfigured,
		Message:                 collection.Message,
		Movies:                  rows,
		Page:                    currentPage,
		PerPage:                 perPage,
		TotalPages:              totalPages,
		Total:                   total,
		RadarrAvailable:         collection.RadarrAvailable,
		TrackerReadiness:        collection.TrackerReadiness,
		Error:                   apiErr,
		RangeStart:              rangeStart,
		RangeEnd:                rangeEnd,
		HasNext:                 hasNext,
		HasPrev:                 hasPrev,
		NextPage:                nextPage,
		PrevPage:                prevPage,
		PerPageParam:            perPageParam,
		ActiveSort:              sortKey,
		SortLinks:               buildSortLinks(q, perPageParam, perPage),
		StatusFilter:            statusFilter,
		SyncPaused:              s.isLibrarySyncPaused(),
		UploadAssistantEnabled:  collection.UploadAssistantEnabled,
		UploadAssistantTrackers: collection.UploadAssistantTrackers,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	encodeErr := json.NewEncoder(w).Encode(resp)
	if encodeErr != nil {
		http.Error(w, encodeErr.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleMoviesStream(w http.ResponseWriter, r *http.Request) {
	if s.analysis == nil {
		http.Error(w, "analysis unavailable", http.StatusServiceUnavailable)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	updates := s.analysis.Subscribe()
	defer s.analysis.Unsubscribe(updates)

	ctx := r.Context()
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()

	_, _ = fmt.Fprintf(w, ": connected\n\n")
	_, _ = fmt.Fprintf(w, "event: refresh\ndata: {}\n\n")
	flusher.Flush()

	for {
		select {
		case <-ctx.Done():
			return
		case <-updates:
			_, _ = fmt.Fprintf(w, "event: refresh\ndata: {}\n\n")
			flusher.Flush()
		case <-keepAlive.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleMoviesSyncTrigger(w http.ResponseWriter, r *http.Request) {
	go s.queueLibraryWork(context.Background(), true)
	if s.analysis != nil {
		s.analysis.Notify()
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "queued"})
}

func (s *Server) handleMoviesSyncPause(w http.ResponseWriter, r *http.Request) {
	s.setLibrarySyncPaused(true)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"paused": true})
}

func (s *Server) handleMoviesSyncResume(w http.ResponseWriter, r *http.Request) {
	s.setLibrarySyncPaused(false)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"paused": false})
}

func (s *Server) handleMovieAnalyzeTMDB(w http.ResponseWriter, r *http.Request) {
	if s.analysis == nil {
		http.Error(w, "analysis unavailable", http.StatusServiceUnavailable)
		return
	}
	if s.analyzer() == nil {
		http.Error(w, "metadata analysis is disabled", http.StatusConflict)
		return
	}

	id := parsePositiveInt(r.URL.Query().Get("id"), 0)
	if id <= 0 {
		http.Error(w, "movie id is required", http.StatusBadRequest)
		return
	}

	radarrMovie, ok := s.cachedRadarrMovie(id)
	if !ok {
		client := s.radarrClient()
		if client == nil {
			http.Error(w, "radarr is not configured", http.StatusServiceUnavailable)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()

		movie, err := client.Movie(ctx, id)
		if err != nil {
			http.Error(w, "failed to load movie from radarr", http.StatusBadGateway)
			return
		}
		radarrMovie = cloneRadarrMovie(*movie)
	}

	fingerprint := analysisFingerprint(radarrMovie)
	entry := s.analysis.ForceEnqueue(radarrMovie.ID, toAnalyzeMovie(radarrMovie), fingerprint)
	if s.analysis != nil {
		s.analysis.Notify()
	}

	queued := entry.Pending
	scheduled := !queued && !entry.Complete && !entry.RetryAt.IsZero()
	resp := map[string]any{
		"id":        radarrMovie.ID,
		"queued":    queued,
		"scheduled": scheduled,
		"attempts":  entry.Attempts,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleMovieMediaInfo(w http.ResponseWriter, r *http.Request) {
	runner := s.mediaInfoRunner()
	if runner == nil {
		http.Error(w, "mediainfo is not configured", http.StatusConflict)
		return
	}

	id := parsePositiveInt(r.URL.Query().Get("id"), 0)
	if id <= 0 {
		http.Error(w, "movie id is required", http.StatusBadRequest)
		return
	}

	radarrMovie, ok := s.cachedRadarrMovie(id)
	if !ok {
		client := s.radarrClient()
		if client == nil {
			http.Error(w, "radarr is not configured", http.StatusServiceUnavailable)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()

		movie, err := client.Movie(ctx, id)
		if err != nil {
			http.Error(w, "failed to load movie from radarr", http.StatusBadGateway)
			return
		}
		radarrMovie = cloneRadarrMovie(*movie)
	}

	if !radarrMovie.HasFile || radarrMovie.MovieFile.ID == 0 {
		http.Error(w, "movie file is unavailable", http.StatusConflict)
		return
	}

	path, err := s.resolveMediaPath(radarrMovie)
	if err != nil {
		http.Error(w, "media file is not accessible: "+err.Error(), http.StatusBadRequest)
		return
	}

	if !s.enqueueMediaInfoScan(radarrMovie, path) {
		http.Error(w, "unable to queue mediainfo analysis", http.StatusServiceUnavailable)
		return
	}

	resp := map[string]any{
		"id":       radarrMovie.ID,
		"queued":   true,
		"filePath": path,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(resp)
}

func paginationRange(page, perPage, pageCount, total int) (int, int) {
	if total == 0 || pageCount == 0 {
		return 0, 0
	}
	if perPage <= 0 {
		perPage = defaultMoviesPerPage
	}
	if page < 1 {
		page = 1
	}
	start := (page-1)*perPage + 1
	if start > total {
		start = total
	}
	end := start + pageCount - 1
	if end > total {
		end = total
	}
	return start, end
}

func normalizeSortKey(raw string) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	switch key {
	case "title", "year", "status":
		return key
	default:
		return "status"
	}
}

func normalizeStatusFilter(raw string) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	switch key {
	case "queued", "scheduled", "adult", "clean":
		return key
	default:
		return ""
	}
}

func buildSortLinks(q url.Values, perPageParam string, perPage int) map[string]string {
	keys := []string{"title", "year", "status"}
	links := make(map[string]string, len(keys))
	for _, key := range keys {
		params := cloneValues(q)
		params.Del("page")
		params.Del("per_page")
		params.Del("pageSize")
		params.Set("sort", key)
		if perPageParam != "" && perPage > 0 {
			params.Set(perPageParam, strconv.Itoa(perPage))
		}
		url := "/movies"
		if encoded := params.Encode(); encoded != "" {
			url += "?" + encoded
		}
		links[key] = url
	}
	return links
}

func cloneValues(q url.Values) url.Values {
	cloned := url.Values{}
	for key, values := range q {
		for _, value := range values {
			cloned.Add(key, value)
		}
	}
	return cloned
}

func preservedQueryParams(q url.Values) []queryParam {
	if len(q) == 0 {
		return nil
	}
	skip := map[string]struct{}{
		"page":     {},
		"per_page": {},
		"pageSize": {},
	}
	keys := make([]string, 0, len(q))
	for key := range q {
		if _, omit := skip[key]; omit {
			continue
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Strings(keys)
	params := make([]queryParam, 0)
	for _, key := range keys {
		values := q[key]
		for _, value := range values {
			params = append(params, queryParam{Key: key, Value: value})
		}
	}
	return params
}

// -- Settings (GET/POST) --

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	section := normalizeSettingsSection(r.URL.Query().Get("section"))
	cfg := s.configCopy()
	d := newSettingsPageData(cfg, cfg.UploadAssistantEntries, section, nil)
	prowlarrOK, prowlarrMsg := s.testProwlarr(r.Context(), false)
	d.ProwlarrConnected = prowlarrOK
	d.ProwlarrMessage = prowlarrMsg
	quiOK, quiMsg := s.testQui(r.Context(), false)
	d.QuiConnected = quiOK
	d.QuiMessage = quiMsg

	renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
	if renderErr != nil {
		http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleSettingsPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "unable to parse form", http.StatusBadRequest)
		return
	}

	section := normalizeSettingsSection(r.FormValue("section"))
	cfg := s.configCopy()

	switch section {
	case settingsSectionRadarr:
		radarrURL := strings.TrimSpace(r.FormValue("radarr_url"))
		radarrKey := strings.TrimSpace(r.FormValue("radarr_apikey"))
		tmdbKey := strings.TrimSpace(r.FormValue("tmdb_apikey"))
		tmdbRootCA := strings.TrimSpace(r.FormValue("tmdb_root_ca"))
		omdbKey := strings.TrimSpace(r.FormValue("omdb_apikey"))
		imdbKey := strings.TrimSpace(r.FormValue("imdb_apikey"))
		mediaInfoPath := strings.TrimSpace(r.FormValue("mediainfo_path"))
		mediaRoot := strings.TrimSpace(r.FormValue("media_root"))
		includeMonitored := r.FormValue("include_monitored") != ""
		includeUnmonitored := r.FormValue("include_unmonitored") != ""
		includeMissing := r.FormValue("include_missing") != ""
		includeExisting := r.FormValue("include_existing") != ""

		saveErr := s.updateConfig(func(cfg *config.Config) {
			cfg.RadarrURL = radarrURL
			cfg.RadarrKey = radarrKey
			cfg.TMDBKey = tmdbKey
			cfg.TMDBRootCA = tmdbRootCA
			cfg.OMDBKey = omdbKey
			cfg.IMDbKey = imdbKey
			cfg.MediaInfoPath = mediaInfoPath
			cfg.MediaRoot = strings.TrimSpace(mediaRoot)
			cfg.IncludeMonitored = includeMonitored
			cfg.IncludeUnmonitored = includeUnmonitored
			cfg.IncludeMissing = includeMissing
			cfg.IncludeExisting = includeExisting
		})
		if saveErr != nil {
			http.Error(w, "failed to save config: "+saveErr.Error(), http.StatusInternalServerError)
			return
		}

		ok, msg := s.testRadarr(r.Context(), true)

		flashType := "success"
		if !ok {
			flashType = "warning"
			if radarrURL != "" && radarrKey != "" {
				flashType = "error"
			}
		}

		updated := s.configCopy()
		d := newSettingsPageData(updated, updated.UploadAssistantEntries, section, &flash{
			Kind:    flashType,
			Message: "Radarr settings saved. " + msg,
		})
		prowlarrOK, prowlarrMsg := s.testProwlarr(r.Context(), false)
		d.ProwlarrConnected = prowlarrOK
		d.ProwlarrMessage = prowlarrMsg
		quiOK, quiMsg := s.testQui(r.Context(), false)
		d.QuiConnected = quiOK
		d.QuiMessage = quiMsg
		renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
		if renderErr != nil {
			http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		}
		return

	case settingsSectionProwlarr:
		prowlarrURL := strings.TrimSpace(r.FormValue("prowlarr_url"))
		prowlarrKey := strings.TrimSpace(r.FormValue("prowlarr_apikey"))

		saveErr := s.updateConfig(func(cfg *config.Config) {
			cfg.ProwlarrURL = prowlarrURL
			cfg.ProwlarrKey = prowlarrKey
		})
		if saveErr != nil {
			http.Error(w, "failed to save config: "+saveErr.Error(), http.StatusInternalServerError)
			return
		}

		ok, msg := s.testProwlarr(r.Context(), true)

		flashType := "success"
		if !ok {
			flashType = "warning"
			if prowlarrURL != "" && prowlarrKey != "" {
				flashType = "error"
			}
		}

		updated := s.configCopy()
		d := newSettingsPageData(updated, updated.UploadAssistantEntries, section, &flash{
			Kind:    flashType,
			Message: "Prowlarr settings saved. " + msg,
		})
		d.ProwlarrConnected = ok
		d.ProwlarrMessage = msg
		quiOK, quiMsg := s.testQui(r.Context(), false)
		d.QuiConnected = quiOK
		d.QuiMessage = quiMsg
		renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
		if renderErr != nil {
			http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		}
		return

	case settingsSectionQui:
		quiURL := strings.TrimSpace(r.FormValue("qui_url"))
		quiKey := strings.TrimSpace(r.FormValue("qui_apikey"))
		quiClientName := strings.TrimSpace(r.FormValue("qui_client_name"))

		saveErr := s.updateConfig(func(cfg *config.Config) {
			urlChanged := strings.TrimSpace(cfg.QuiURL) != quiURL
			keyChanged := strings.TrimSpace(cfg.QuiKey) != quiKey
			cfg.QuiURL = quiURL
			cfg.QuiKey = quiKey
			if quiClientName != "" {
				cfg.QuiClientName = quiClientName
			} else if strings.TrimSpace(cfg.QuiClientName) == "" {
				cfg.QuiClientName = "Uplink"
			}
			if urlChanged || keyChanged || quiURL == "" || quiKey == "" {
				cfg.QuiClientKeys = nil
			}
		})
		if saveErr != nil {
			http.Error(w, "failed to save config: "+saveErr.Error(), http.StatusInternalServerError)
			return
		}

		ok, msg := s.testQui(r.Context(), true)

		flashType := "success"
		if !ok {
			flashType = "warning"
			if quiURL != "" && quiKey != "" {
				flashType = "error"
			}
		}

		updated := s.configCopy()
		d := newSettingsPageData(updated, updated.UploadAssistantEntries, section, &flash{
			Kind:    flashType,
			Message: "Qui settings saved. " + msg,
		})
		d.QuiConnected = ok
		d.QuiMessage = msg
		prowlarrOK, prowlarrMsg := s.testProwlarr(r.Context(), false)
		d.ProwlarrConnected = prowlarrOK
		d.ProwlarrMessage = prowlarrMsg
		quiOK, quiMsg := s.testQui(r.Context(), false)
		d.QuiConnected = quiOK
		d.QuiMessage = quiMsg
		renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
		if renderErr != nil {
			http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		}
		return

	case settingsSectionUploadAssistant:
		uaEnabled := r.FormValue("ua_enabled") != ""
		uaPython := strings.TrimSpace(r.FormValue("ua_python"))
		uaWorkDir := strings.TrimSpace(r.FormValue("ua_workdir"))

		effectivePython := uaPython
		if effectivePython == "" {
			effectivePython = config.DefaultUploadAssistantPython
		}
		effectiveWorkDir := uaWorkDir
		if effectiveWorkDir == "" {
			effectiveWorkDir = config.DefaultUploadAssistantWorkDir
		}

		saveErr := s.updateConfig(func(cfg *config.Config) {
			cfg.UploadAssistantEnabled = uaEnabled
			cfg.UploadAssistantPython = effectivePython
			cfg.UploadAssistantWorkDir = effectiveWorkDir
		})
		if saveErr != nil {
			http.Error(w, "failed to save config: "+saveErr.Error(), http.StatusInternalServerError)
			return
		}

		updated := s.configCopy()
		d := newSettingsPageData(updated, updated.UploadAssistantEntries, section, &flash{
			Kind:    "success",
			Message: "Upload Assistant settings saved.",
		})
		prowlarrOK, prowlarrMsg := s.testProwlarr(r.Context(), false)
		d.ProwlarrConnected = prowlarrOK
		d.ProwlarrMessage = prowlarrMsg
		quiOK, quiMsg := s.testQui(r.Context(), false)
		d.QuiConnected = quiOK
		d.QuiMessage = quiMsg
		renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
		if renderErr != nil {
			http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		}
		return

	case settingsSectionConfigBuilder:
		uaEntries, entriesErr := parseUploadAssistantEntries(r.PostForm)
		if entriesErr != nil {
			d := newSettingsPageData(cfg, uaEntries, section, &flash{
				Kind:    "error",
				Message: "Invalid Upload Assistant entry: " + entriesErr.Error(),
			})
			renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
			if renderErr != nil {
				http.Error(w, renderErr.Error(), http.StatusInternalServerError)
			}
			return
		}

		if _, buildErr := config.BuildUploadAssistantConfig(uaEntries); buildErr != nil {
			d := newSettingsPageData(cfg, uaEntries, section, &flash{
				Kind:    "error",
				Message: "Upload Assistant config is invalid: " + buildErr.Error(),
			})
			renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
			if renderErr != nil {
				http.Error(w, renderErr.Error(), http.StatusInternalServerError)
			}
			return
		}

		saveErr := s.updateConfig(func(cfg *config.Config) {
			cfg.UploadAssistantEntries = uaEntries
			cfg.UploadAssistantConfig = ""
		})
		if saveErr != nil {
			http.Error(w, "failed to save config: "+saveErr.Error(), http.StatusInternalServerError)
			return
		}

		updated := s.configCopy()
		d := newSettingsPageData(updated, updated.UploadAssistantEntries, section, &flash{
			Kind:    "success",
			Message: "Upload Assistant config builder saved.",
		})
		prowlarrOK, prowlarrMsg := s.testProwlarr(r.Context(), false)
		d.ProwlarrConnected = prowlarrOK
		d.ProwlarrMessage = prowlarrMsg
		quiOK, quiMsg := s.testQui(r.Context(), false)
		d.QuiConnected = quiOK
		d.QuiMessage = quiMsg
		renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
		if renderErr != nil {
			http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		}
		return

	case settingsSectionUserArgs:
		normalizeMultiline := func(raw string) string {
			if raw == "" {
				return ""
			}
			n := strings.ReplaceAll(raw, "\r\n", "\n")
			n = strings.TrimRight(n, "\n")
			return n
		}
		uaUserArgs := normalizeMultiline(r.FormValue("ua_user_args"))

		saveErr := s.updateConfig(func(cfg *config.Config) {
			cfg.UploadAssistantUserArgs = uaUserArgs
		})
		if saveErr != nil {
			http.Error(w, "failed to save config: "+saveErr.Error(), http.StatusInternalServerError)
			return
		}

		updated := s.configCopy()
		d := newSettingsPageData(updated, updated.UploadAssistantEntries, section, &flash{
			Kind:    "success",
			Message: "user_args.json overrides saved.",
		})
		prowlarrOK, prowlarrMsg := s.testProwlarr(r.Context(), false)
		d.ProwlarrConnected = prowlarrOK
		d.ProwlarrMessage = prowlarrMsg
		renderErr := s.render(w, page{Title: d.Title, Template: "settings.content", Flash: d.Flash, Data: d, Subnav: settingsSubnav(section)})
		if renderErr != nil {
			http.Error(w, renderErr.Error(), http.StatusInternalServerError)
		}
		return
	}

	// Fallback to Radarr section if an unknown section was posted.
	http.Redirect(w, r, "/settings?section="+settingsSectionRadarr, http.StatusSeeOther)
}
