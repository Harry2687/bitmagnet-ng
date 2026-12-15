package matchlab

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

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/hashicorp/golang-lru/v2/expirable"
	"golang.org/x/sync/semaphore"
	"golang.org/x/sync/singleflight"
	"golang.org/x/time/rate"
)

var ErrNotFound = errors.New("matchlab: match not found")

type Client interface {
	Match(ctx context.Context, req MatchRequest) (MatchResponse, error)
}

type MatchRequest struct {
	Title       string
	RawName     string
	ContentType model.ContentType
	Year        model.Year
}

type ExternalIDs struct {
	TMDB  string `json:"tmdb"`
	IMDb  string `json:"imdb"`
	TVDB  string `json:"tvdb"`
	AniDB string `json:"anidb"`
}

type MatchResponse struct {
	ID               string      `json:"id"`
	Type             string      `json:"type"`
	Title            string      `json:"title"`
	OriginalTitle    string      `json:"original_title"`
	ReleaseDate      string      `json:"release_date"`
	Year             uint16      `json:"year"`
	Overview         string      `json:"overview"`
	OriginalLanguage string      `json:"original_language"`
	PosterURL        string      `json:"poster_url"`
	Genres           []string    `json:"genres"`
	ExternalIDs      ExternalIDs `json:"external_ids"`
	Confidence       float64     `json:"confidence"`
}

type cacheEntry struct {
	resp     MatchResponse
	notFound bool
}

type client struct {
	cfg        Config
	baseURL    *url.URL
	initErr    error
	httpClient *http.Client
	limiter    *rate.Limiter
	sem        *semaphore.Weighted
	cache      *expirable.LRU[string, cacheEntry]
	sf         singleflight.Group
}

func NewClient(cfg Config, httpClient *http.Client) Client {
	norm := normalizeConfig(cfg)
	parsedURL, initErr := parseHTTPBaseURL(norm.BaseURL)

	if httpClient == nil {
		httpClient = &http.Client{
			Transport: &http.Transport{
				MaxIdleConns:        32,
				MaxIdleConnsPerHost: 16,
			},
		}
	}

	return &client{
		cfg:        norm,
		baseURL:    parsedURL,
		initErr:    initErr,
		httpClient: httpClient,
		limiter:    rate.NewLimiter(rate.Every(norm.RateLimit), norm.RateLimitBurst),
		sem:        semaphore.NewWeighted(int64(norm.MaxConcurrentRequests)),
		cache:      expirable.NewLRU[string, cacheEntry](defaultCacheSize, nil, defaultCacheTTL),
	}
}

func parseHTTPBaseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid matchlab base_url: %w", err)
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("matchlab base_url scheme must be http or https, got %q", u.Scheme)
	}

	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("matchlab base_url must specify a host")
	}

	return u, nil
}

func (c *client) Match(ctx context.Context, req MatchRequest) (MatchResponse, error) {
	if c.initErr != nil {
		return MatchResponse{}, c.initErr
	}

	title := strings.TrimSpace(req.Title)
	rawName := strings.TrimSpace(req.RawName)

	if title == "" && rawName == "" {
		return MatchResponse{}, ErrNotFound
	}

	cacheKey := fmt.Sprintf(
		"%s|%s|%s|%d",
		strings.ToLower(title),
		strings.ToLower(rawName),
		string(req.ContentType),
		req.Year,
	)

	if entry, ok := c.cache.Get(cacheKey); ok {
		if entry.notFound {
			return MatchResponse{}, ErrNotFound
		}

		return entry.resp, nil
	}

	val, err, _ := c.sf.Do(cacheKey, func() (any, error) {
		if entry, ok := c.cache.Get(cacheKey); ok {
			if entry.notFound {
				return MatchResponse{}, ErrNotFound
			}

			return entry.resp, nil
		}

		resp, reqErr := c.doMatch(ctx, title, rawName, req.ContentType, req.Year)
		if reqErr != nil {
			if errors.Is(reqErr, ErrNotFound) {
				c.cache.Add(cacheKey, cacheEntry{notFound: true})
			}

			return MatchResponse{}, reqErr
		}

		c.cache.Add(cacheKey, cacheEntry{resp: resp})

		return resp, nil
	})
	if err != nil {
		return MatchResponse{}, err
	}

	resp, ok := val.(MatchResponse)
	if !ok {
		return MatchResponse{}, errors.New("unexpected matchlab singleflight result type")
	}

	return resp, nil
}

func (c *client) doMatch(
	ctx context.Context,
	title string,
	rawName string,
	contentType model.ContentType,
	year model.Year,
) (MatchResponse, error) {
	if err := c.sem.Acquire(ctx, 1); err != nil {
		return MatchResponse{}, err
	}
	defer c.sem.Release(1)

	if err := c.limiter.Wait(ctx); err != nil {
		return MatchResponse{}, err
	}

	endpoint := strings.TrimRight(c.baseURL.String(), "/") + "/v1/match"

	reqURL, err := url.Parse(endpoint)
	if err != nil {
		return MatchResponse{}, fmt.Errorf("build matchlab endpoint: %w", err)
	}

	q := reqURL.Query()
	if title != "" {
		q.Set("title", title)
	}

	if rawName != "" {
		q.Set("raw_name", rawName)
	}

	if contentType != "" {
		q.Set("type", string(contentType))
	}

	if !year.IsNil() {
		q.Set("year", strconv.Itoa(int(year)))
	}

	reqURL.RawQuery = q.Encode()

	reqCtx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodGet, reqURL.String(), nil)
	if err != nil {
		return MatchResponse{}, fmt.Errorf("build matchlab request: %w", err)
	}

	httpReq.Header.Set("Accept", "application/json")

	if apiKey := strings.TrimSpace(c.cfg.APIKey); apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return MatchResponse{}, fmt.Errorf("execute matchlab request: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, defaultMaxBodyBytes+1))
	if err != nil {
		return MatchResponse{}, fmt.Errorf("read matchlab response: %w", err)
	}

	if int64(len(body)) > defaultMaxBodyBytes {
		return MatchResponse{}, fmt.Errorf(
			"matchlab response exceeded max body size of %d bytes",
			defaultMaxBodyBytes,
		)
	}

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNoContent {
		return MatchResponse{}, ErrNotFound
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return MatchResponse{}, fmt.Errorf("matchlab returned HTTP %d", resp.StatusCode)
	}

	var parsed MatchResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return MatchResponse{}, fmt.Errorf("decode matchlab response: %w", err)
	}

	if strings.TrimSpace(parsed.ID) == "" || strings.TrimSpace(parsed.Title) == "" {
		return MatchResponse{}, ErrNotFound
	}

	return parsed, nil
}
