package prowlarr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func NewClient(rawURL, apiKey string) (*Client, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, errors.New("prowlarr: empty url")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("prowlarr: parse url: %w", err)
	}
	if parsed.Scheme == "" {
		parsed.Scheme = "http"
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return &Client{
		baseURL:    strings.TrimRight(parsed.String(), "/"),
		apiKey:     strings.TrimSpace(apiKey),
		httpClient: &http.Client{Timeout: 12 * time.Second},
	}, nil
}

func (c *Client) Indexers(ctx context.Context) ([]Indexer, error) {
	if c == nil {
		return nil, errors.New("prowlarr: client is nil")
	}
	var indexers []Indexer
	if err := c.get(ctx, "/api/v1/indexer", &indexers); err != nil {
		return nil, err
	}
	return indexers, nil
}

func (c *Client) DownloadClients(ctx context.Context) ([]DownloadClient, error) {
	if c == nil {
		return nil, errors.New("prowlarr: client is nil")
	}
	var clients []DownloadClient
	if err := c.get(ctx, "/api/v1/downloadclient", &clients); err != nil {
		return nil, err
	}
	return clients, nil
}

func (c *Client) get(ctx context.Context, path string, v interface{}) error {
	return c.do(ctx, http.MethodGet, path, nil, v)
}

func (c *Client) do(ctx context.Context, method, path string, payload interface{}, v interface{}) error {
	if ctx == nil {
		ctx = context.Background()
	}
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("prowlarr: marshal payload: %w", err)
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("prowlarr: new request: %w", err)
	}
	if c.apiKey != "" {
		req.Header.Set("X-Api-Key", c.apiKey)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("prowlarr: http request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("prowlarr: http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if v == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	decoder := json.NewDecoder(resp.Body)
	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("prowlarr: decode response: %w", err)
	}
	return nil
}

type Indexer struct {
	ID                 int     `json:"id"`
	Name               string  `json:"name"`
	Implementation     string  `json:"implementation"`
	ImplementationName string  `json:"implementationName"`
	AppProfileID       int     `json:"appProfileId"`
	AppProfileName     string  `json:"appProfileName"`
	Protocol           string  `json:"protocol"`
	Fields             []Field `json:"fields"`
}

type Field struct {
	Name        string      `json:"name"`
	Label       string      `json:"label"`
	Type        string      `json:"type"`
	Value       interface{} `json:"value"`
	Advanced    bool        `json:"advanced"`
	Hidden      Boolish     `json:"hidden"`
	HelpText    string      `json:"helpText"`
	Placeholder string      `json:"placeholder"`
}

type DownloadClient struct {
	ID                 int     `json:"id"`
	Name               string  `json:"name"`
	Implementation     string  `json:"implementation"`
	ImplementationName string  `json:"implementationName"`
	ConfigContract     string  `json:"configContract"`
	Protocol           string  `json:"protocol"`
	Fields             []Field `json:"fields"`
}

type Boolish bool

func (b *Boolish) UnmarshalJSON(data []byte) error {
	if b == nil {
		return errors.New("prowlarr: boolish is nil")
	}

	var boolVal bool
	if err := json.Unmarshal(data, &boolVal); err == nil {
		*b = Boolish(boolVal)
		return nil
	}

	if string(data) == "null" {
		*b = Boolish(false)
		return nil
	}

	var str string
	if err := json.Unmarshal(data, &str); err != nil {
		return fmt.Errorf("prowlarr: parse boolish: %w", err)
	}

	switch strings.ToLower(strings.TrimSpace(str)) {
	case "", "false", "0", "no", "off", "visible", "show", "never":
		*b = Boolish(false)
		return nil
	case "true", "1", "yes", "on", "hidden", "hide", "always":
		*b = Boolish(true)
		return nil
	default:
		return fmt.Errorf("prowlarr: parse boolish: unexpected value %q", str)
	}
}

func (b Boolish) Bool() bool {
	return bool(b)
}

func (f Field) StringValue() string {
	switch v := f.Value.(type) {
	case string:
		return v
	case fmt.Stringer:
		return v.String()
	case float64:
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%f", v), "0"), ".")
	case bool:
		if v {
			return "true"
		}
		return "false"
	case nil:
		return ""
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprint(v)
		}
		return string(b)
	}
}

func (f Field) StringSlice() []string {
	switch v := f.Value.(type) {
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			switch vv := item.(type) {
			case string:
				out = append(out, vv)
			case float64:
				out = append(out, strings.TrimRight(strings.TrimRight(fmt.Sprintf("%f", vv), "0"), "."))
			case bool:
				if vv {
					out = append(out, "true")
				} else {
					out = append(out, "false")
				}
			case nil:
				out = append(out, "")
			default:
				out = append(out, fmt.Sprint(vv))
			}
		}
		return out
	case []string:
		return append([]string(nil), v...)
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return nil
		}
		if strings.Contains(trimmed, "\n") {
			parts := strings.Split(trimmed, "\n")
			out := make([]string, 0, len(parts))
			for _, p := range parts {
				out = append(out, strings.TrimSpace(p))
			}
			return out
		}
		if strings.Contains(trimmed, ",") {
			parts := strings.Split(trimmed, ",")
			out := make([]string, 0, len(parts))
			for _, p := range parts {
				out = append(out, strings.TrimSpace(p))
			}
			return out
		}
		return []string{trimmed}
	default:
		str := f.StringValue()
		if str == "" {
			return nil
		}
		return []string{str}
	}
}
