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
}

func NewDefaultConfig() Config {
	return Config{
		Enabled:            false,
		TokenDuration:      7 * 24 * time.Hour,
		AllowAnonymousRead: false,
	}
}
