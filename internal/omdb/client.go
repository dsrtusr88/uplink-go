package omdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Client provides a minimal OMDb API wrapper.
type Client struct {
	APIKey  string
	BaseURL string
	HTTP    *http.Client
}

// NewClient builds a client using the supplied API key.
func NewClient(apiKey string) *Client {
	return &Client{
		APIKey:  apiKey,
		BaseURL: "https://www.omdbapi.com/",
		HTTP:    &http.Client{Timeout: 10 * time.Second},
	}
}

// MovieDetails contains the parts of the OMDb response we use.
type MovieDetails struct {
	Title    string `json:"Title"`
	Rated    string `json:"Rated"`
	Genre    string `json:"Genre"`
	Type     string `json:"Type"`
	Response string `json:"Response"`
	Error    string `json:"Error"`
}

// MovieByID fetches a title by IMDB id (tt123...).
func (c *Client) MovieByID(ctx context.Context, imdbID string) (*MovieDetails, error) {
	if c == nil {
		return nil, fmt.Errorf("omdb client is nil")
	}
	if c.APIKey == "" {
		return nil, fmt.Errorf("omdb api key not configured")
	}
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 10 * time.Second}
	}

	u, err := url.Parse(c.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse base url: %w", err)
	}
	q := u.Query()
	q.Set("apikey", c.APIKey)
	q.Set("i", imdbID)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("omdb request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("omdb returned %d", resp.StatusCode)
	}

	var details MovieDetails
	if err := json.NewDecoder(resp.Body).Decode(&details); err != nil {
		return nil, fmt.Errorf("decode omdb: %w", err)
	}

	if details.Response == "False" {
		return nil, fmt.Errorf("omdb error: %s", details.Error)
	}

	return &details, nil
}
