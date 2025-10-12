package tpdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

const defaultBaseURL = "https://theporndb.net"

// Client knows how to query ThePornDB's REST API.
type Client struct {
	APIKey  string
	BaseURL string
	HTTP    *http.Client
}

// NewClient returns a Client configured for the supplied API key.
func NewClient(apiKey string) *Client {
	return &Client{
		APIKey:  strings.TrimSpace(apiKey),
		BaseURL: defaultBaseURL,
		HTTP: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

// SearchRequest captures the identifiers used when querying TPDB.
type SearchRequest struct {
	Title  string
	Year   int
	ImdbID string
	TmdbID int
}

// Match summarizes a movie returned by TPDB.
type Match struct {
	ID          string
	Title       string
	Aliases     []string
	ReleaseDate string
	Year        int
}

// SearchResponse bundles matches from a TPDB search.
type SearchResponse struct {
	Matches []Match
}

// Search queries TPDB for a movie match.
func (c *Client) Search(ctx context.Context, req SearchRequest) (*SearchResponse, error) {
	if c == nil {
		return nil, errors.New("tpdb client is nil")
	}
	if c.APIKey == "" {
		return nil, errors.New("tpdb api key is required")
	}
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 12 * time.Second}
	}

	if strings.TrimSpace(req.ImdbID) == "" && req.TmdbID == 0 && strings.TrimSpace(req.Title) == "" {
		return nil, errors.New("tpdb search requires a title or ID")
	}

	endpoint, err := c.searchURL(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("tpdb request: %w", err)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	httpReq.Header.Set("X-API-Key", c.APIKey)

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("tpdb request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, fmt.Errorf("tpdb read body: %w", err)
	}

	if resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(body))
		if snippet == "" {
			snippet = resp.Status
		}
		return nil, fmt.Errorf("tpdb returned %d: %s", resp.StatusCode, snippet)
	}

	var payload any
	if len(body) > 0 {
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, fmt.Errorf("decode tpdb response: %w", err)
		}
	}

	if payload == nil {
		return &SearchResponse{Matches: nil}, nil
	}

	if errMsg := extractError(payload); errMsg != "" {
		return nil, errors.New(errMsg)
	}

	matches := extractMatches(payload)
	if len(matches) == 0 {
		return &SearchResponse{Matches: nil}, nil
	}

	if len(matches) > 10 {
		matches = matches[:10]
	}
	return &SearchResponse{Matches: matches}, nil
}

func (c *Client) searchURL(req SearchRequest) (string, error) {
	base, err := url.Parse(c.BaseURL)
	if err != nil {
		return "", fmt.Errorf("parse tpdb base url: %w", err)
	}

	base.Path = path.Join(base.Path, "api", "v1", "movies")

	q := base.Query()
	if strings.TrimSpace(req.Title) != "" {
		q.Set("query", strings.TrimSpace(req.Title))
	}
	if req.Year > 0 {
		q.Set("year", strconv.Itoa(req.Year))
	}
	if strings.TrimSpace(req.ImdbID) != "" {
		q.Set("imdb_id", strings.TrimSpace(req.ImdbID))
	}
	if req.TmdbID > 0 {
		q.Set("tmdb_id", strconv.Itoa(req.TmdbID))
	}
	q.Set("per_page", "10")
	base.RawQuery = q.Encode()

	return base.String(), nil
}

func extractError(payload any) string {
	switch v := payload.(type) {
	case map[string]any:
		if errVal, ok := v["error"]; ok {
			if msg := strings.TrimSpace(fmt.Sprint(errVal)); msg != "" {
				return msg
			}
		}
		if errs, ok := v["errors"]; ok {
			switch arr := errs.(type) {
			case []any:
				for _, item := range arr {
					if msg := extractError(item); msg != "" {
						return msg
					}
				}
			default:
				if msg := strings.TrimSpace(fmt.Sprint(arr)); msg != "" {
					return msg
				}
			}
		}
		for _, child := range v {
			if msg := extractError(child); msg != "" {
				return msg
			}
		}
	case []any:
		for _, child := range v {
			if msg := extractError(child); msg != "" {
				return msg
			}
		}
	}
	return ""
}

func extractMatches(payload any) []Match {
	seen := make(map[string]struct{})
	return collectMatches(payload, seen)
}

func collectMatches(node any, seen map[string]struct{}) []Match {
	switch v := node.(type) {
	case map[string]any:
		title, hasTitle := firstString(v, "title", "name")
		if hasTitle {
			match := Match{Title: title}
			if id, ok := firstString(v, "id", "uuid", "slug"); ok {
				match.ID = id
			}
			if aliases, ok := stringSlice(v["aliases"]); ok {
				match.Aliases = aliases
			} else if alt, ok := stringSlice(v["alternative_titles"]); ok {
				match.Aliases = alt
			}
			if release, ok := firstString(v, "release_date", "released", "date", "releaseDate"); ok {
				match.ReleaseDate = release
				if year := parseYear(release); year > 0 {
					match.Year = year
				}
			}
			if match.Year == 0 {
				if yearVal, ok := firstString(v, "year", "release_year"); ok {
					if year, err := strconv.Atoi(strings.TrimSpace(yearVal)); err == nil {
						match.Year = year
					}
				}
			}

			key := match.ID
			if key == "" {
				key = strings.ToLower(match.Title)
			}
			if _, exists := seen[key]; !exists && titleLooksLikeMovie(v) {
				seen[key] = struct{}{}
				rest := collectMatchesFromChildren(v, seen)
				return append([]Match{match}, rest...)
			}
		}
		return collectMatchesFromChildren(v, seen)
	case []any:
		var out []Match
		for _, child := range v {
			out = append(out, collectMatches(child, seen)...)
		}
		return out
	default:
		return nil
	}
}

func collectMatchesFromChildren(m map[string]any, seen map[string]struct{}) []Match {
	var out []Match
	for _, child := range m {
		out = append(out, collectMatches(child, seen)...)
	}
	return out
}

func firstString(m map[string]any, keys ...string) (string, bool) {
	for _, key := range keys {
		if raw, ok := m[key]; ok {
			if str, ok := raw.(string); ok {
				trimmed := strings.TrimSpace(str)
				if trimmed != "" {
					return trimmed, true
				}
			}
		}
	}
	return "", false
}

func stringSlice(raw any) ([]string, bool) {
	arr, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		str := strings.TrimSpace(fmt.Sprint(item))
		if str != "" {
			out = append(out, str)
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func parseYear(val string) int {
	val = strings.TrimSpace(val)
	if len(val) >= 4 {
		yearStr := val[:4]
		if year, err := strconv.Atoi(yearStr); err == nil {
			return year
		}
	}
	return 0
}

func titleLooksLikeMovie(m map[string]any) bool {
	if typ, ok := firstString(m, "type", "__typename", "category"); ok {
		lower := strings.ToLower(typ)
		if strings.Contains(lower, "movie") || strings.Contains(lower, "film") {
			return true
		}
		if strings.Contains(lower, "scene") || strings.Contains(lower, "actor") {
			return false
		}
	}
	if _, ok := firstString(m, "id", "uuid", "slug"); ok {
		return true
	}
	if _, ok := m["aliases"]; ok {
		return true
	}
	if _, ok := m["alternative_titles"]; ok {
		return true
	}
	return false
}
