package external

import (
	"bytes"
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

const maxRedirects = 5

// ParseHTTPURL validates and parses an HTTP or HTTPS URL.
func ParseHTTPURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("URL scheme must be http or https, got %q", u.Scheme)
	}

	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("URL must specify a host")
	}

	return u, nil
}

// NewHTTPClient creates an HTTP client enforcing private-IP and allowed-host guards.
func NewHTTPClient(allowPrivate bool, allowedHosts []string) *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	if !allowPrivate {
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
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}

	return &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("exceeded maximum redirects")
			}

			return ValidateURL(req.URL, allowPrivate, allowedHosts)
		},
	}
}

// ValidateURL verifies scheme, private-IP policy, and optional allowed_hosts rules.
func ValidateURL(u *url.URL, allowPrivate bool, allowedHosts []string) error {
	if u == nil {
		return errors.New("nil URL")
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("disallowed URL scheme %q", u.Scheme)
	}

	hostname := strings.ToLower(u.Hostname())
	host := strings.ToLower(u.Host)

	if hostname == "" {
		return errors.New("URL missing host")
	}

	if !allowPrivate {
		if addr, err := netip.ParseAddr(hostname); err == nil && isPrivateOrReservedIP(addr) {
			return fmt.Errorf("host %q resolves to non-public IP", hostname)
		}
	}

	if len(allowedHosts) > 0 {
		for _, allowed := range allowedHosts {
			pattern := strings.ToLower(strings.TrimSpace(allowed))
			if pattern == "" {
				continue
			}

			if strings.HasPrefix(pattern, "*.") {
				suffix := pattern[1:]
				if strings.HasSuffix(hostname, suffix) && len(hostname) > len(suffix) {
					return nil
				}

				continue
			}

			if hostname == pattern || host == pattern {
				return nil
			}
		}

		return fmt.Errorf("host %q is not in allowed_hosts", u.Host)
	}

	return nil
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

func postJSON(
	ctx context.Context,
	client *http.Client,
	provider ResolvedProvider,
	reqBody []byte,
) (int, []byte, error) {
	if err := ValidateURL(provider.ParsedURL, provider.AllowPrivate, provider.AllowedHosts); err != nil {
		return 0, nil, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, provider.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(
		reqCtx,
		http.MethodPost,
		provider.URL,
		bytes.NewReader(reqBody),
	)
	if err != nil {
		return 0, nil, fmt.Errorf("build external classifier request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	if provider.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+provider.APIKey)
	}

	for k, v := range provider.Headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("execute external classifier request: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, provider.MaxBodyBytes+1))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("read external classifier response: %w", err)
	}

	if int64(len(body)) > provider.MaxBodyBytes {
		return resp.StatusCode, nil, fmt.Errorf(
			"external classifier response exceeded max body size of %d bytes",
			provider.MaxBodyBytes,
		)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return resp.StatusCode, nil, fmt.Errorf("external classifier returned HTTP %d", resp.StatusCode)
	}

	return resp.StatusCode, body, nil
}
