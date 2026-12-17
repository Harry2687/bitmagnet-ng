package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

const (
	defaultProxyUserHeader = "Remote-User"
	maxProxyUsernameLen    = 255
)

// ProxyAuthenticator extracts and validates identity headers from requests
// originating within configured TrustedProxies.
type ProxyAuthenticator struct {
	enabled         bool
	userHeader      string
	roleHeader      string
	groupsHeader    string
	adminGroups     map[string]struct{}
	adminUsers      map[string]struct{}
	defaultRole     Role
	trustedPrefixes []netip.Prefix
}

var _ Authenticator = (*ProxyAuthenticator)(nil)

// ValidateConfig validates static authentication configuration constraints.
func ValidateConfig(cfg Config) error {
	_, err := NewProxyAuthenticator(cfg.Proxy)
	return err
}

// NewProxyAuthenticator parses and validates reverse-proxy authentication settings.
func NewProxyAuthenticator(cfg ProxyConfig) (*ProxyAuthenticator, error) {
	userHeader := strings.TrimSpace(cfg.UserHeader)
	if userHeader == "" {
		userHeader = defaultProxyUserHeader
	}

	defaultRole := RoleReadOnly

	if rawRole := strings.TrimSpace(cfg.DefaultRole); rawRole != "" {
		parsed, err := ParseRole(rawRole)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy default role %q: %w", rawRole, err)
		}

		defaultRole = parsed
	}

	prefixes, err := parseTrustedProxies(cfg.TrustedProxies)
	if err != nil {
		return nil, err
	}

	return &ProxyAuthenticator{
		enabled:         cfg.Enabled,
		userHeader:      userHeader,
		roleHeader:      strings.TrimSpace(cfg.RoleHeader),
		groupsHeader:    strings.TrimSpace(cfg.GroupsHeader),
		adminGroups:     toLowerSet(cfg.AdminGroups),
		adminUsers:      toLowerSet(cfg.AdminUsers),
		defaultRole:     defaultRole,
		trustedPrefixes: prefixes,
	}, nil
}

const authMethodProxy = "proxy"

// Authenticate implements Authenticator for trusted reverse-proxy requests.
func (p *ProxyAuthenticator) Authenticate(_ context.Context, req Request) (Identity, bool, error) {
	username, ok := p.Extract(req)
	if !ok {
		return Identity{}, false, nil
	}

	return Identity{
		Authenticated: true,
		AuthMethod:    authMethodProxy,
		Username:      username,
		Role:          p.ResolveRole(req.Headers, username, nil),
	}, true, nil
}

// Extract verifies peer trust and extracts a sanitized proxy username header.
func (p *ProxyAuthenticator) Extract(req Request) (string, bool) {
	if p == nil || !p.enabled || req.Headers == nil {
		return "", false
	}

	if !p.isTrustedRemoteAddr(req.RemoteAddr) {
		return "", false
	}

	rawUser := strings.TrimSpace(req.Headers.Get(p.userHeader))
	if rawUser == "" || len(rawUser) > maxProxyUsernameLen || hasControlChar(rawUser) {
		return "", false
	}

	return rawUser, true
}

// ResolveRole determines the effective role using headers, admin lists, and DB fallback.
func (p *ProxyAuthenticator) ResolveRole(headers http.Header, username string, dbRole *Role) Role {
	if p == nil {
		return RoleAnonymous
	}

	if p.roleHeader != "" && headers != nil {
		if rawRole := strings.TrimSpace(headers.Get(p.roleHeader)); rawRole != "" {
			if parsed, err := ParseRole(rawRole); err == nil {
				return parsed
			}

			return p.defaultRole
		}
	}

	if _, ok := p.adminUsers[strings.ToLower(strings.TrimSpace(username))]; ok {
		return RoleAdmin
	}

	if p.groupsHeader != "" && len(p.adminGroups) > 0 && headers != nil {
		for _, val := range headers.Values(p.groupsHeader) {
			if containsMatchingGroup(val, p.adminGroups) {
				return RoleAdmin
			}
		}

		return p.defaultRole
	}

	if dbRole != nil {
		return *dbRole
	}

	return p.defaultRole
}

func (p *ProxyAuthenticator) isTrustedRemoteAddr(remoteAddr string) bool {
	if p == nil || len(p.trustedPrefixes) == 0 {
		return false
	}

	addr, ok := parseRemoteIP(remoteAddr)
	if !ok {
		return false
	}

	for _, prefix := range p.trustedPrefixes {
		if prefix.Contains(addr) {
			return true
		}
	}

	return false
}

func parseTrustedProxies(raw []string) ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, len(raw))

	for _, entry := range raw {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}

		if strings.Contains(trimmed, "/") {
			prefix, err := netip.ParsePrefix(trimmed)
			if err != nil {
				return nil, fmt.Errorf("invalid proxy trusted CIDR %q: %w", trimmed, err)
			}

			prefixes = append(prefixes, normalizePrefix(prefix))

			continue
		}

		stripped := strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]")

		addr, err := netip.ParseAddr(stripped)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy trusted CIDR %q: %w", trimmed, err)
		}

		addr = addr.Unmap()
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}

	return prefixes, nil
}

func normalizePrefix(prefix netip.Prefix) netip.Prefix {
	addr := prefix.Addr()
	if addr.Is4In6() {
		if bits := prefix.Bits() - 96; bits >= 0 {
			return netip.PrefixFrom(addr.Unmap(), bits).Masked()
		}
	}

	return prefix.Masked()
}

func parseRemoteIP(raw string) (netip.Addr, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return netip.Addr{}, false
	}

	if ap, err := netip.ParseAddrPort(trimmed); err == nil {
		addr := ap.Addr().Unmap()
		return addr, addr.IsValid()
	}

	stripped := strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]")
	if addr, err := netip.ParseAddr(stripped); err == nil {
		addr = addr.Unmap()
		return addr, addr.IsValid()
	}

	return netip.Addr{}, false
}

func toLowerSet(items []string) map[string]struct{} {
	if len(items) == 0 {
		return nil
	}

	set := make(map[string]struct{}, len(items))

	for _, item := range items {
		normalized := strings.ToLower(strings.TrimSpace(item))
		if normalized != "" {
			set[normalized] = struct{}{}
		}
	}

	return set
}

func containsMatchingGroup(headerValue string, adminGroups map[string]struct{}) bool {
	tokens := strings.FieldsFunc(headerValue, func(r rune) bool {
		return r == ',' || r == ';' || r == '|'
	})

	for _, token := range tokens {
		if _, ok := adminGroups[strings.ToLower(strings.TrimSpace(token))]; ok {
			return true
		}
	}

	return false
}

func hasControlChar(s string) bool {
	for i := range len(s) {
		b := s[i]
		if b < 0x20 || b == 0x7f {
			return true
		}
	}

	return false
}
