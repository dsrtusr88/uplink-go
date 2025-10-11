// internal/radarr/client.go
package radarr

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client is a tiny Radarr API client for the bits we use.
type Client struct {
	base   string
	apiKey string
	http   *http.Client
}

// New creates a Radarr client.
// base should look like: http://127.0.0.1:7878  (no trailing / required)
func New(base, apiKey string) *Client {
	return &Client{
		base:   strings.TrimRight(base, "/"),
		apiKey: apiKey,
		http: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

// makeURL builds a request URL and injects the apikey.
// We avoid url.JoinPath because it returns (string, error) and can be finicky
// with base URLs that include ports and/or existing paths.
func (c *Client) makeURL(p string, q url.Values) string {
	u, err := url.Parse(c.base)
	if err != nil {
		// Fallback: best effort with the raw base
		return c.base + p
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u.Path = strings.TrimRight(u.Path, "/") + p

	if q == nil {
		q = url.Values{}
	}
	if c.apiKey != "" {
		q.Set("apikey", c.apiKey)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// do performs the HTTP call and decodes JSON into out (if non-nil).
func (c *Client) do(method, path string, query url.Values, out any) error {
	req, err := http.NewRequest(method, c.makeURL(path, query), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("radarr %s %s -> %s", method, path, resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// ---- Minimal models we care about ----

// Movie represents a subset of Radarr's /api/v3/movie payload.
// Add fields as you need them later.
type Movie struct {
	ID          int        `json:"id"`
	Title       string     `json:"title"`
	Year        int        `json:"year"`
	TmdbID      int        `json:"tmdbId"`
	ImdbID      string     `json:"imdbId"`
	HasFile     bool       `json:"hasFile"`
	Path        string     `json:"path"`
	Monitored   bool       `json:"monitored"`
	MovieFile   *MovieFile `json:"movieFile,omitempty"`
	QualityProfileID int   `json:"qualityProfileId"`
}

// MovieFile is present when HasFile is true.
type MovieFile struct {
	ID          int     `json:"id"`
	RelativePath string  `json:"relativePath"`
	Size        int64   `json:"size"`
	Quality     Quality `json:"quality"`
}

// Quality holds the chosen quality info.
type Quality struct {
	Quality QualityDetail `json:"quality"`
}

// QualityDetail names the quality selection.
type QualityDetail struct {
	Name string `json:"name"`
}

// ---- API methods ----

// Movies lists movies from Radarr.
func (c *Client) Movies() ([]Movie, error) {
	var out []Movie
	if err := c.do(http.MethodGet, "/api/v3/movie", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Ping can be used by a health handler to validate connectivity.
func (c *Client) Ping() error {
	// /api/v3/system/status is a lightweight call that requires apikey
	var dummy map[string]any
	if err := c.do(http.MethodGet, "/api/v3/system/status", nil, &dummy); err != nil {
		return err
	}
	// quick sanity check
	if _, ok := dummy["version"]; !ok {
		return errors.New("radarr status missing 'version'")
	}
	return nil
}
