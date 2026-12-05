package auth

import (
	"fmt"
	"strings"
)

type Role string

const (
	RoleAdmin     Role = "admin"
	RoleReadOnly  Role = "read_only"
	RoleAnonymous Role = "anonymous"
)

func (r Role) String() string {
	return string(r)
}

func (r Role) CanRead() bool {
	return r == RoleAdmin || r == RoleReadOnly
}

func (r Role) IsAdmin() bool {
	return r == RoleAdmin
}

func ParseRole(raw string) (Role, error) {
	switch Role(strings.ToLower(strings.TrimSpace(raw))) {
	case RoleAdmin:
		return RoleAdmin, nil
	case RoleReadOnly:
		return RoleReadOnly, nil
	default:
		return "", fmt.Errorf("%w: invalid role %q (expected 'read_only' or 'admin')", ErrInvalidInput, raw)
	}
}

// EffectiveRole clamps an API key role by the owning user's role so an API key
// can never grant higher privileges than its owner currently holds.
func EffectiveRole(userRole, keyRole Role) Role {
	if userRole == RoleAdmin && keyRole == RoleAdmin {
		return RoleAdmin
	}

	return RoleReadOnly
}
