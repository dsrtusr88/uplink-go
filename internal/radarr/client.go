package radarr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"time"
)

const defaultHTTPTimeout = 60 * time.Second
const (
	dialTimeout         = 5 * time.Second
	tlsHandshakeTimeout = 5 * time.Second
	// responseHeaderTimeout gives Radarr extra time to start streaming large
	// responses (such as when requesting all movies).
	responseHeaderTimeout = 30 * time.Second
)

// Client is a tiny Radarr API client.
type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

// NewClient builds a Client and normalizes the base URL to include /api/v3.
// This avoids using url.JoinPath (which returns two values and caused the build error).
func NewClient(rawBaseURL, apiKey string) (*Client, error) {
	if rawBaseURL == "" {
		return nil, fmt.Errorf("baseURL is required")
	}
	if apiKey == "" {
		return nil, fmt.Errorf("apiKey is required")
	}

	u, err := url.Parse(rawBaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse baseURL: %w", err)
	}

	// Ensure path always ends up like: <existing-path>/api/v3
	u.Path = path.Join(u.Path, "api", "v3")

	return &Client{
		BaseURL: u.String(),
		APIKey:  apiKey,
		HTTP:    newHTTPClient(),
	}, nil
}

func newHTTPClient() *http.Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   dialTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ResponseHeaderTimeout: responseHeaderTimeout,
	}

	return &http.Client{
		Timeout:   defaultHTTPTimeout,
		Transport: transport,
	}
}

// SystemStatus represents Radarr's /system/status payload subset.
type SystemStatus struct {
	Version      string `json:"version"`
	InstanceName string `json:"instanceName"`
}

// Movie contains the subset of Radarr movie fields used by the app.
type Movie struct {
	ID           int       `json:"id"`
	Title        string    `json:"title"`
	Year         int       `json:"year"`
	TmdbID       int       `json:"tmdbId"`
	ImdbID       string    `json:"imdbId"`
	Path         string    `json:"path"`
	Genres       []string  `json:"genres"`
	HasFile      bool      `json:"hasFile"`
	Monitored    bool      `json:"monitored"`
	LastInfoSync time.Time `json:"lastInfoSync"`
	MovieFile    MovieFile `json:"movieFile"`
}

// MovieFile captures the metadata for a downloaded movie file tracked by Radarr.
type MovieFile struct {
	ID           int        `json:"id"`
	RelativePath string     `json:"relativePath"`
	Path         string     `json:"path"`
	Size         int64      `json:"size"`
	Quality      Quality    `json:"quality"`
	MediaInfo    MediaInfo  `json:"mediaInfo"`
	ReleaseGroup string     `json:"releaseGroup"`
	Edition      string     `json:"edition"`
	Languages    []Language `json:"languages"`
}

// Quality describes Radarr's quality metadata block for a movie file.
type Quality struct {
	Quality  QualityDetail   `json:"quality"`
	Revision QualityRevision `json:"revision"`
}

// QualityDetail contains the primary quality attributes reported by Radarr.
type QualityDetail struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Resolution int    `json:"resolution"`
	Modifier   string `json:"modifier"`
}

// QualityRevision captures repack/real information for a release.
type QualityRevision struct {
	Version  int  `json:"version"`
	Real     int  `json:"real"`
	IsRepack bool `json:"isRepack"`
}

// MediaInfo surfaces a subset of the technical metadata Radarr records.
type MediaInfo struct {
	Container             string  `json:"container"`
	VideoCodec            string  `json:"videoCodec"`
	VideoDynamicRange     string  `json:"videoDynamicRange"`
	VideoDynamicRangeType string  `json:"videoDynamicRangeType"`
	VideoBitDepth         int     `json:"videoBitDepth"`
	VideoBitrate          int64   `json:"videoBitrate"`
	VideoFps              float64 `json:"videoFps"`
	Width                 int     `json:"width"`
	Height                int     `json:"height"`
	Resolution            string  `json:"resolution"`
	RunTime               string  `json:"runTime"`
	ScanType              string  `json:"scanType"`
	AudioFormat           string  `json:"audioFormat"`
	AudioCodec            string  `json:"audioCodec"`
	AudioBitrate          int64   `json:"audioBitrate"`
	AudioChannels         float64 `json:"audioChannels"`
	AudioStreamCount      int     `json:"audioStreamCount"`
	AudioLanguages        string  `json:"audioLanguages"`
	Subtitles             string  `json:"subtitles"`
}

// Language represents a language entry associated with the movie file.
type Language struct {
	Name string `json:"name"`
}

// buildURL appends a resource path.
func (c *Client) buildURL(p string, q map[string]string) (string, error) {
	u, err := url.Parse(c.BaseURL)
	if err != nil {
		return "", fmt.Errorf("parse client baseURL: %w", err)
	}

	u.Path = path.Join(u.Path, p)

	qq := u.Query()
	for k, v := range q {
		qq.Set(k, v)
	}
	u.RawQuery = qq.Encode()

	return u.String(), nil
}

func (c *Client) do(ctx context.Context, method, resource string, query map[string]string, out any) error {
	if c == nil {
		return errors.New("radarr client is nil")
	}
	if c.HTTP == nil {
		c.HTTP = newHTTPClient()
	}

	url, err := c.buildURL(resource, query)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return fmt.Errorf("new request: %w", err)
	}

	req.Header.Set("X-Api-Key", c.APIKey)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("radarr request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("radarr %s returned %d: %s", resource, resp.StatusCode, string(body))
	}

	if out == nil {
		return nil
	}

	dec := json.NewDecoder(resp.Body)
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// SystemStatus fetches Radarr's /system/status endpoint to confirm connectivity.
func (c *Client) SystemStatus(ctx context.Context) (*SystemStatus, error) {
	var status SystemStatus
	if err := c.do(ctx, http.MethodGet, "system/status", nil, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

// Movies returns the configured library movies from Radarr.
func (c *Client) Movies(ctx context.Context) ([]Movie, error) {
	var movies []Movie
	if err := c.do(ctx, http.MethodGet, "movie", nil, &movies); err != nil {
		return nil, err
	}
	return movies, nil
}

// Movie returns the details for a single Radarr movie by ID.
func (c *Client) Movie(ctx context.Context, id int) (*Movie, error) {
	if id <= 0 {
		return nil, fmt.Errorf("movie id must be positive")
	}
	var movie Movie
	resource := path.Join("movie", strconv.Itoa(id))
	if err := c.do(ctx, http.MethodGet, resource, nil, &movie); err != nil {
		return nil, err
	}
	return &movie, nil
}
