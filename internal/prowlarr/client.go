package prowlarr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	maxRedirects      = 5
	prowlarrUserAgent = "bitmagnet-prowlarr-crawler/1.0"
)

// IndexerField represents a single configuration field returned by Prowlarr's indexer API.
type IndexerField struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

// Indexer represents a torrent indexer configured in Prowlarr.
type Indexer struct {
	ID                 int            `json:"id"`
	Name               string         `json:"name"`
	DefinitionName     string         `json:"definitionName"`
	Implementation     string         `json:"implementation"`
	ImplementationName string         `json:"implementationName"`
	Protocol           string         `json:"protocol"`
	Enable             bool           `json:"enable"`
	Fields             []IndexerField `json:"fields"`
}

// BaseURL returns the indexer's configured baseUrl/url field when present.
func (idx Indexer) BaseURL() string {
	for _, f := range idx.Fields {
		name := strings.ToLower(strings.TrimSpace(f.Name))
		if name != "baseurl" && name != "url" {
			continue
		}

		if s, ok := f.Value.(string); ok {
			return strings.TrimSpace(s)
		}
	}

	return ""
}

// IsBitmagnetSelf reports whether idx appears to point back to a bitmagnet instance.
func IsBitmagnetSelf(idx Indexer) bool {
	candidates := []string{
		idx.Name,
		idx.DefinitionName,
		idx.Implementation,
		idx.ImplementationName,
		idx.BaseURL(),
	}

	for _, c := range candidates {
		lower := strings.ToLower(strings.TrimSpace(c))
		if strings.Contains(lower, "bitmagnet") {
			return true
		}

		if strings.HasSuffix(strings.TrimRight(lower, "/"), "/torznab") {
			return true
		}
	}

	return false
}

// DownloadResult contains either a downloaded .torrent payload or a magnet URI returned via redirect.
type DownloadResult struct {
	TorrentBytes []byte
	MagnetURI    string
}

// Client communicates with Prowlarr's v1 API and per-indexer Torznab endpoints.
type Client struct {
	baseURL         *url.URL
	apiKey          string
	httpClient      *http.Client
	maxFeedBytes    int64
	maxTorrentBytes int64
}

func NewClient(cfg Config, httpClient *http.Client) (*Client, error) {
	cfg = cfg.normalized()

	parsedURL, err := validateBaseURL(cfg.URL)
	if err != nil {
		return nil, err
	}

	if cfg.APIKey == "" {
		return nil, errors.New("prowlarr api_key is required")
	}

	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: cfg.Timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if strings.EqualFold(req.URL.Scheme, "magnet") {
					return http.ErrUseLastResponse
				}

				if len(via) >= maxRedirects {
					return errors.New("prowlarr client exceeded maximum redirects")
				}

				_, uErr := validateBaseURL(req.URL.String())

				return uErr
			},
		}
	}

	return &Client{
		baseURL:         parsedURL,
		apiKey:          cfg.APIKey,
		httpClient:      httpClient,
		maxFeedBytes:    cfg.MaxFeedBytes,
		maxTorrentBytes: cfg.MaxTorrentBytes,
	}, nil
}

func validateBaseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil {
		return nil, fmt.Errorf("invalid prowlarr URL: %w", err)
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("prowlarr URL scheme must be http or https, got %q", u.Scheme)
	}

	if u.Host == "" || strings.TrimSpace(u.Hostname()) == "" {
		return nil, errors.New("prowlarr URL must specify a host")
	}

	return u, nil
}

// ListIndexers fetches all indexers configured in Prowlarr via GET /api/v1/indexer.
func (c *Client) ListIndexers(ctx context.Context) ([]Indexer, error) {
	endpoint := c.baseURL.String() + "/api/v1/indexer"

	body, err := c.getBytes(ctx, endpoint, c.maxFeedBytes, true)
	if err != nil {
		return nil, err
	}

	var indexers []Indexer
	if err := json.Unmarshal(body, &indexers); err != nil {
		return nil, fmt.Errorf("decode prowlarr indexers: %w", err)
	}

	return indexers, nil
}

// FetchIndexerRSS fetches the latest Torznab RSS search results for an indexer.
func (c *Client) FetchIndexerRSS(
	ctx context.Context,
	indexerID int,
	categories []int,
	limit int,
) ([]byte, error) {
	q := url.Values{}
	q.Set("t", "search")
	q.Set("extended", "1")
	q.Set("limit", strconv.Itoa(limit))

	if len(categories) > 0 {
		cats := make([]string, 0, len(categories))
		for _, cat := range categories {
			cats = append(cats, strconv.Itoa(cat))
		}

		q.Set("cat", strings.Join(cats, ","))
	}

	endpoint := fmt.Sprintf("%s/%d/api?%s", c.baseURL.String(), indexerID, q.Encode())

	return c.getBytes(ctx, endpoint, c.maxFeedBytes, true)
}

// DownloadTorrent downloads a .torrent payload or captures a magnet: redirect,
// attaching X-Api-Key only for same-host Prowlarr links.
func (c *Client) DownloadTorrent(ctx context.Context, rawURL string) (DownloadResult, error) {
	parsed, err := validateBaseURL(rawURL)
	if err != nil {
		return DownloadResult{}, err
	}

	sameHost := strings.EqualFold(parsed.Host, c.baseURL.Host)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return DownloadResult{}, fmt.Errorf("create prowlarr request: %w", err)
	}

	req.Header.Set("User-Agent", prowlarrUserAgent)

	if sameHost {
		req.Header.Set("X-Api-Key", c.apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if resp != nil {
			defer func() {
				_ = resp.Body.Close()
			}()

			if magnet, ok := magnetRedirectFromResponse(resp); ok {
				return DownloadResult{MagnetURI: magnet}, nil
			}
		}

		return DownloadResult{}, fmt.Errorf("prowlarr request failed: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	if magnet, ok := magnetRedirectFromResponse(resp); ok {
		return DownloadResult{MagnetURI: magnet}, nil
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return DownloadResult{}, fmt.Errorf("prowlarr returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxTorrentBytes+1))
	if err != nil {
		return DownloadResult{}, fmt.Errorf("read prowlarr response: %w", err)
	}

	if int64(len(body)) > c.maxTorrentBytes {
		return DownloadResult{}, fmt.Errorf(
			"prowlarr response exceeded maximum size of %d bytes",
			c.maxTorrentBytes,
		)
	}

	return DownloadResult{TorrentBytes: body}, nil
}

func magnetRedirectFromResponse(resp *http.Response) (string, bool) {
	if resp == nil || !isRedirectStatus(resp.StatusCode) {
		return "", false
	}

	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if strings.HasPrefix(strings.ToLower(loc), "magnet:") {
		return loc, true
	}

	return "", false
}

func isRedirectStatus(code int) bool {
	return code == http.StatusMovedPermanently ||
		code == http.StatusFound ||
		code == http.StatusSeeOther ||
		code == http.StatusTemporaryRedirect ||
		code == http.StatusPermanentRedirect
}

func (c *Client) getBytes(ctx context.Context, rawURL string, maxBytes int64, sendAPIKey bool) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create prowlarr request: %w", err)
	}

	req.Header.Set("User-Agent", prowlarrUserAgent)

	if sendAPIKey {
		req.Header.Set("X-Api-Key", c.apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("prowlarr request failed: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("prowlarr returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read prowlarr response: %w", err)
	}

	if int64(len(body)) > maxBytes {
		return nil, fmt.Errorf("prowlarr response exceeded maximum size of %d bytes", maxBytes)
	}

	return body, nil
}
