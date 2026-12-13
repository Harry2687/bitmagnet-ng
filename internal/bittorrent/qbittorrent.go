package bittorrent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"
)

type qbittorrentClient struct {
	cfg        QBittorrentConfig
	baseURL    *url.URL
	httpClient *http.Client
	mu         sync.Mutex
	loggedIn   bool
}

func newQBittorrentClient(
	cfg QBittorrentConfig,
	timeout time.Duration,
	transport http.RoundTripper,
) *qbittorrentClient {
	jar, _ := cookiejar.New(nil)
	parsedURL, _ := validateClientURL(cfg.URL)

	client := &http.Client{
		Timeout:   timeout,
		Jar:       jar,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxHTTPRedirects {
				return errors.New("qBittorrent client exceeded maximum redirects")
			}

			_, err := validateClientURL(req.URL.String())

			return err
		},
	}

	return &qbittorrentClient{
		cfg:        cfg,
		baseURL:    parsedURL,
		httpClient: client,
	}
}

func (c *qbittorrentClient) Info() ClientInfo {
	configured := c.baseURL != nil

	return ClientInfo{
		ID:              ClientIDQBittorrent,
		Name:            "qBittorrent",
		Enabled:         c.cfg.Enabled,
		Configured:      configured,
		URL:             c.cfg.URL,
		DefaultCategory: c.cfg.Category,
		DefaultSavePath: c.cfg.SavePath,
		DefaultPaused:   c.cfg.Paused,
	}
}

func (c *qbittorrentClient) ensureAuthenticated(ctx context.Context, force bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !force && c.loggedIn {
		return nil
	}

	if c.cfg.Username == "" && c.cfg.Password == "" {
		c.loggedIn = true
		return nil
	}

	form := url.Values{}
	form.Set("username", c.cfg.Username)
	form.Set("password", c.cfg.Password)

	endpoint := c.baseURL.String() + "/api/v2/auth/login"

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("create qBittorrent login request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", c.baseURL.String()+"/")
	req.Header.Set("Origin", c.baseURL.Scheme+"://"+c.baseURL.Host)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("qBittorrent login failed: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if readErr != nil {
		return fmt.Errorf("read qBittorrent login response: %w", readErr)
	}

	if resp.StatusCode == http.StatusNoContent {
		// qBittorrent 5.x returns 204 No Content when the caller is already authenticated
		// via AuthSubnetWhitelistEnabled or an active session.
		c.loggedIn = true

		return nil
	}

	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "Ok." {
		return fmt.Errorf("qBittorrent authentication rejected (HTTP %d)", resp.StatusCode)
	}

	c.loggedIn = true

	return nil
}

func (c *qbittorrentClient) AddMagnet(ctx context.Context, req AddRequest) error {
	if !c.cfg.Enabled || c.baseURL == nil {
		return ErrClientNotEnabled
	}

	if err := c.ensureAuthenticated(ctx, false); err != nil {
		return err
	}

	status, body, err := c.postAddMagnet(ctx, req)
	if err != nil {
		return err
	}

	if status == http.StatusForbidden {
		if authErr := c.ensureAuthenticated(ctx, true); authErr != nil {
			return authErr
		}

		status, body, err = c.postAddMagnet(ctx, req)
		if err != nil {
			return err
		}
	}

	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return fmt.Errorf(
			"qBittorrent add torrent failed (HTTP %d): %s",
			status,
			strings.TrimSpace(string(body)),
		)
	}

	return nil
}

func (c *qbittorrentClient) postAddMagnet(ctx context.Context, addReq AddRequest) (int, []byte, error) {
	form := url.Values{}
	form.Set("urls", addReq.MagnetURI)

	category := strings.TrimSpace(addReq.Category)
	if category == "" {
		category = c.cfg.Category
	}

	if category != "" {
		form.Set("category", category)
	}

	savePath := strings.TrimSpace(addReq.SavePath)
	if savePath == "" {
		savePath = c.cfg.SavePath
	}

	if savePath != "" {
		form.Set("savepath", savePath)
	}

	paused := c.cfg.Paused
	if addReq.Paused != nil {
		paused = *addReq.Paused
	}

	if paused {
		form.Set("paused", "true")
		form.Set("stopped", "true")
	}

	endpoint := c.baseURL.String() + "/api/v2/torrents/add"

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, fmt.Errorf("create qBittorrent add request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", c.baseURL.String()+"/")
	req.Header.Set("Origin", c.baseURL.Scheme+"://"+c.baseURL.Host)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("send torrent to qBittorrent: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("read qBittorrent response: %w", err)
	}

	return resp.StatusCode, body, nil
}

func (c *qbittorrentClient) TestConnection(ctx context.Context) TestResult {
	if c.baseURL == nil {
		return TestResult{OK: false, Error: "qBittorrent URL is not configured"}
	}

	if err := c.ensureAuthenticated(ctx, true); err != nil {
		return TestResult{OK: false, Error: err.Error()}
	}

	endpoint := c.baseURL.String() + "/api/v2/app/version"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return TestResult{OK: false, Error: err.Error()}
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return TestResult{OK: false, Error: err.Error()}
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return TestResult{OK: false, Error: err.Error()}
	}

	if resp.StatusCode != http.StatusOK {
		return TestResult{
			OK:    false,
			Error: fmt.Sprintf("qBittorrent returned HTTP %d", resp.StatusCode),
		}
	}

	return TestResult{
		OK:      true,
		Version: strings.TrimSpace(string(body)),
	}
}
