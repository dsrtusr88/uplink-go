package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"time"
)

// Client provides minimal access to TMDB movie metadata.
type Client struct {
	APIKey  string
	BaseURL string
	HTTP    *http.Client
}

// NewClient builds a TMDB client using the supplied API key.
func NewClient(apiKey string) *Client {
	return &Client{
		APIKey:  apiKey,
		BaseURL: "https://api.themoviedb.org/3",
		HTTP:    &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) buildURL(parts ...string) (string, error) {
	base, err := url.Parse(c.BaseURL)
	if err != nil {
		return "", fmt.Errorf("parse baseURL: %w", err)
	}
	joined := base.Path
	for _, p := range parts {
		joined = path.Join(joined, p)
	}
	base.Path = joined

	q := base.Query()
	q.Set("api_key", c.APIKey)
	base.RawQuery = q.Encode()
	return base.String(), nil
}

// MovieDetails represents the subset of TMDB movie fields we care about.
type MovieDetails struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Adult    bool   `json:"adult"`
	IMDBID   string `json:"imdb_id"`
	Overview string `json:"overview"`
}

// Movie retrieves movie details from TMDB by TMDB ID.
func (c *Client) Movie(ctx context.Context, tmdbID int) (*MovieDetails, error) {
	if c == nil {
		return nil, fmt.Errorf("tmdb client is nil")
	}
	if c.APIKey == "" {
		return nil, fmt.Errorf("tmdb api key not configured")
	}
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 10 * time.Second}
	}

	url, err := c.buildURL("movie", fmt.Sprintf("%d", tmdbID))
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tmdb request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("tmdb returned %d", resp.StatusCode)
	}

	var details MovieDetails
	if err := json.NewDecoder(resp.Body).Decode(&details); err != nil {
		return nil, fmt.Errorf("decode tmdb: %w", err)
	}

	return &details, nil
}
