package auth

import "time"

type Config struct {
	// Enabled enables authentication across HTTP endpoints and GraphQL resolvers.
	Enabled bool
	// JWTSecret signs JWT session tokens. When empty, a secret is generated and persisted in key_values.
	JWTSecret string
	// TokenDuration controls how long issued JWT session tokens remain valid.
	TokenDuration time.Duration
	// AllowAnonymousRead allows unauthenticated read-only queries and feeds when Enabled is true.
	AllowAnonymousRead bool
	// InitialAdminUsername optionally bootstraps an initial admin account if no users exist yet.
	InitialAdminUsername string
	// InitialAdminPassword sets the password for InitialAdminUsername when bootstrapping the initial admin.
	InitialAdminPassword string
	// Proxy configures reverse-proxy header authentication (for example Remote-User).
	Proxy ProxyConfig
}

type ProxyConfig struct {
	// Enabled accepts identity headers from requests originating within TrustedProxies.
	Enabled bool
	// UserHeader names the header containing the authenticated username (default Remote-User).
	UserHeader string
	// RoleHeader optionally names a header containing the user's role ("read_only" or "admin").
	RoleHeader string
	// GroupsHeader optionally names a header containing group names (comma/semicolon/pipe separated).
	GroupsHeader string
	// AdminGroups lists group names (case-insensitive) that map to the admin role.
	AdminGroups []string
	// AdminUsers lists usernames (case-insensitive) that map to the admin role.
	AdminUsers []string
	// DefaultRole sets the role assigned to proxy users without an explicit admin mapping.
	DefaultRole string
	// TrustedProxies lists proxy IP addresses or CIDR ranges allowed to supply identity headers.
	TrustedProxies []string
	// AutoProvision creates a local auth_users record on first login for unknown proxy usernames.
	AutoProvision bool
}

func NewDefaultConfig() Config {
	return Config{
		Enabled:            false,
		TokenDuration:      7 * 24 * time.Hour,
		AllowAnonymousRead: false,
		Proxy: ProxyConfig{
			Enabled:     false,
			UserHeader:  "Remote-User",
			DefaultRole: RoleReadOnly.String(),
		},
	}
}
