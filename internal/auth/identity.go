package auth

import (
	"context"
	"errors"
	"net/http"
)

var (
	ErrUnauthorized       = errors.New("authentication required")
	ErrForbidden          = errors.New("insufficient permissions")
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrNotFound           = errors.New("not found")
	ErrInvalidInput       = errors.New("invalid input")
	ErrConflict           = errors.New("already exists")
	ErrLastAdmin          = errors.New("cannot remove or demote the last enabled admin")
)

type Identity struct {
	Authenticated bool
	AuthMethod    string
	UserID        string
	Username      string
	Role          Role
	APIKeyID      string
}

func (i Identity) CanRead() bool {
	return i.Role.CanRead()
}

func (i Identity) IsAdmin() bool {
	return i.Role.IsAdmin()
}

type AuthRequest struct {
	BearerToken string
	APIKey      string
	Headers     http.Header
	RemoteAddr  string
}

type Authenticator interface {
	Authenticate(ctx context.Context, req AuthRequest) (Identity, bool, error)
}

type identityContextKey struct{}

func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityContextKey{}, id)
}

func FromContext(ctx context.Context) (Identity, bool) {
	if ctx == nil {
		return Identity{}, false
	}

	id, ok := ctx.Value(identityContextKey{}).(Identity)

	return id, ok
}
