package imdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

const defaultBaseURL = "https://imdb-api.com/en/API"

// Client performs lookups against the imdb-api.com Title endpoint.
type Client struct {
	APIKey  string
	BaseURL string
	HTTP    *http.Client
}

// NewClient constructs a Client for the provided API key.
func NewClient(apiKey string) *Client {
	return &Client{
		APIKey:  strings.TrimSpace(apiKey),
		BaseURL: defaultBaseURL,
		HTTP: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

// TitleDetails captures the metadata needed from the IMDb API response.
type TitleDetails struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Type          string `json:"type"`
	Year          string `json:"year"`
	Genres        string `json:"genres"`
	ContentRating string `json:"contentRating"`
	ErrorMessage  string `json:"errorMessage"`
}

// Title fetches metadata for the supplied IMDb ID.
func (c *Client) Title(ctx context.Context, imdbID string) (*TitleDetails, error) {
	if c == nil {
		return nil, errors.New("imdb client is nil")
	}
	if imdbID == "" {
		return nil, errors.New("imdb id is required")
	}
	if c.APIKey == "" {
		return nil, errors.New("imdb api key is required")
	}
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 12 * time.Second}
	}

	base, err := url.Parse(c.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse base url: %w", err)
	}
	base.Path = path.Join(base.Path, "Title", c.APIKey, imdbID)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("imdb request: %w", err)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("imdb request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("imdb returned %d: %s", resp.StatusCode, string(body))
	}

	var details TitleDetails
	if err := json.NewDecoder(resp.Body).Decode(&details); err != nil {
		return nil, fmt.Errorf("decode imdb response: %w", err)
	}
	if msg := strings.TrimSpace(details.ErrorMessage); msg != "" {
		return nil, errors.New(msg)
	}
	return &details, nil
}
