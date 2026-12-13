package rss

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

const (
	maxHTTPRedirects = 5
	rssUserAgent     = "bitmagnet-rss-poller/1.0"
)

// ValidateHTTPURL validates that raw is an HTTP(S) URL with a non-empty host
// and (unless allowPrivate is true) does not target private/loopback literals.
func ValidateHTTPURL(raw string, allowPrivate bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("URL scheme must be http or https, got %q", u.Scheme)
	}

	host := strings.TrimSpace(u.Hostname())
	if u.Host == "" || host == "" {
		return nil, errors.New("URL must specify a host")
	}

	if !allowPrivate {
		if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
			return nil, fmt.Errorf("host %q is disallowed unless rss.allow_private is enabled", host)
		}

		if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
			if isPrivateOrReservedIP(ip) {
				return nil, fmt.Errorf(
					"non-public IP %s is disallowed unless rss.allow_private is enabled",
					ip,
				)
			}
		}
	}

	return u, nil
}

func isPrivateOrReservedIP(addr netip.Addr) bool {
	addr = addr.Unmap()

	return !addr.IsValid() ||
		addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() ||
		!addr.IsGlobalUnicast()
}

// NewHTTPClient builds an HTTP client with timeout, redirect validation, and SSRF IP filtering.
func NewHTTPClient(cfg Config) *http.Client {
	cfg = cfg.normalized()

	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	if !cfg.AllowPrivate {
		dialer.Control = func(_ string, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("invalid resolved address %q: %w", address, err)
			}

			addr, err := netip.ParseAddr(host)
			if err != nil {
				return fmt.Errorf("invalid resolved IP %q: %w", host, err)
			}

			if isPrivateOrReservedIP(addr) {
				return fmt.Errorf("connection to non-public IP %s is disallowed", addr)
			}

			return nil
		}
	}

	transport := &http.Transport{
		DialContext:         dialer.DialContext,
		MaxIdleConns:        50,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
	}

	return &http.Client{
		Timeout:   cfg.DefaultTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if strings.EqualFold(req.URL.Scheme, "magnet") {
				return http.ErrUseLastResponse
			}

			if len(via) >= maxHTTPRedirects {
				return errors.New("exceeded maximum redirects")
			}

			_, err := ValidateHTTPURL(req.URL.String(), cfg.AllowPrivate)

			return err
		},
	}
}

func fetchBoundedBytes(
	ctx context.Context,
	client *http.Client,
	rawURL string,
	headers map[string]string,
	maxBytes int64,
	allowPrivate bool,
) ([]byte, error) {
	parsedURL, err := ValidateHTTPURL(rawURL, allowPrivate)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create HTTP request: %w", err)
	}

	req.Header.Set("User-Agent", rssUserAgent)

	for k, v := range headers {
		trimmedKey := strings.TrimSpace(k)
		if trimmedKey == "" {
			continue
		}

		req.Header.Set(trimmedKey, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", parsedURL.Redacted(), err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, parsedURL.Redacted())
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if int64(len(body)) > maxBytes {
		return nil, fmt.Errorf("response body exceeded maximum size of %d bytes", maxBytes)
	}

	return body, nil
}

type torrentDownloadResult struct {
	TorrentBytes []byte
	MagnetURI    string
}

func fetchTorrentOrMagnet(
	ctx context.Context,
	client *http.Client,
	rawURL string,
	headers map[string]string,
	maxBytes int64,
	allowPrivate bool,
) (torrentDownloadResult, error) {
	parsedURL, err := ValidateHTTPURL(rawURL, allowPrivate)
	if err != nil {
		return torrentDownloadResult{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return torrentDownloadResult{}, fmt.Errorf("create HTTP request: %w", err)
	}

	req.Header.Set("User-Agent", rssUserAgent)

	for k, v := range headers {
		trimmedKey := strings.TrimSpace(k)
		if trimmedKey == "" {
			continue
		}

		req.Header.Set(trimmedKey, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		if resp != nil {
			defer func() {
				_ = resp.Body.Close()
			}()

			if magnet, ok := magnetRedirectFromResponse(resp); ok {
				return torrentDownloadResult{MagnetURI: magnet}, nil
			}
		}

		return torrentDownloadResult{}, fmt.Errorf("fetch %s: %w", parsedURL.Redacted(), err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	if magnet, ok := magnetRedirectFromResponse(resp); ok {
		return torrentDownloadResult{MagnetURI: magnet}, nil
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return torrentDownloadResult{}, fmt.Errorf("HTTP %d from %s", resp.StatusCode, parsedURL.Redacted())
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return torrentDownloadResult{}, fmt.Errorf("read response body: %w", err)
	}

	if int64(len(body)) > maxBytes {
		return torrentDownloadResult{}, fmt.Errorf("response body exceeded maximum size of %d bytes", maxBytes)
	}

	return torrentDownloadResult{TorrentBytes: body}, nil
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
