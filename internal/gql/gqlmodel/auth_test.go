package gqlmodel

import (
	"context"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubGQLAuthService struct {
	cfg    auth.Config
	status auth.Status
}

func (s stubGQLAuthService) Config() auth.Config { return s.cfg }

func (s stubGQLAuthService) Status(context.Context) (auth.Status, error) {
	return s.status, nil
}

func (stubGQLAuthService) EnsureInitialAdmin(context.Context) error { return nil }

func (stubGQLAuthService) SetupInitialAdmin(context.Context, string, string) (auth.User, string, error) {
	return auth.User{}, "", nil
}

func (stubGQLAuthService) Login(context.Context, string, string) (auth.User, string, error) {
	return auth.User{}, "", nil
}

func (stubGQLAuthService) RevokeToken(context.Context, string) error { return nil }

func (stubGQLAuthService) Authenticate(context.Context, auth.Request) (auth.Identity, error) {
	return auth.Identity{}, nil
}

func (stubGQLAuthService) ListUsers(context.Context) ([]auth.User, error) { return nil, nil }

func (stubGQLAuthService) GetUser(context.Context, string) (auth.User, error) {
	return auth.User{}, nil
}

func (stubGQLAuthService) GetUserByUsername(context.Context, string) (auth.User, error) {
	return auth.User{}, nil
}

func (stubGQLAuthService) CreateUser(context.Context, auth.CreateUserInput) (auth.User, error) {
	return auth.User{}, nil
}

func (stubGQLAuthService) UpdateUser(context.Context, auth.UpdateUserInput) (auth.User, error) {
	return auth.User{}, nil
}

func (stubGQLAuthService) DeleteUser(context.Context, string) error { return nil }

func (stubGQLAuthService) ChangePassword(context.Context, string, string, string) error { return nil }

func (stubGQLAuthService) SetPasswordByUsername(context.Context, string, string) error { return nil }

func (stubGQLAuthService) ListAPIKeys(context.Context, string, bool) ([]auth.APIKey, error) {
	return nil, nil
}

func (stubGQLAuthService) CreateAPIKey(
	context.Context,
	auth.Identity,
	auth.CreateAPIKeyInput,
) (auth.CreateAPIKeyResult, error) {
	return auth.CreateAPIKeyResult{}, nil
}

func (stubGQLAuthService) DeleteAPIKey(context.Context, auth.Identity, string) error { return nil }

func TestRequireReadAndAdminGuards(t *testing.T) {
	t.Parallel()

	t.Run("allows access when auth is disabled", func(t *testing.T) {
		t.Parallel()

		svc := stubGQLAuthService{cfg: auth.Config{Enabled: false}}
		require.NoError(t, RequireRead(t.Context(), svc))
		require.NoError(t, RequireAdmin(t.Context(), svc))
	})

	t.Run("enforces read and admin permissions when auth is enabled", func(t *testing.T) {
		t.Parallel()

		svc := stubGQLAuthService{cfg: auth.Config{Enabled: true}}

		anonCtx := auth.WithIdentity(t.Context(), auth.Identity{Role: auth.RoleAnonymous})
		require.ErrorIs(t, RequireRead(anonCtx, svc), auth.ErrUnauthorized)
		require.ErrorIs(t, RequireAdmin(anonCtx, svc), auth.ErrUnauthorized)

		anonReadCtx := auth.WithIdentity(t.Context(), auth.Identity{
			Authenticated: false,
			Role:          auth.RoleReadOnly,
		})
		require.NoError(t, RequireRead(anonReadCtx, svc))
		require.ErrorIs(t, RequireAdmin(anonReadCtx, svc), auth.ErrUnauthorized)

		readUserCtx := auth.WithIdentity(t.Context(), auth.Identity{
			Authenticated: true,
			UserID:        "u1",
			Role:          auth.RoleReadOnly,
		})
		require.NoError(t, RequireRead(readUserCtx, svc))
		require.ErrorIs(t, RequireAdmin(readUserCtx, svc), auth.ErrForbidden)

		adminCtx := auth.WithIdentity(t.Context(), auth.Identity{
			Authenticated: true,
			UserID:        "u2",
			Role:          auth.RoleAdmin,
		})
		require.NoError(t, RequireRead(adminCtx, svc))
		require.NoError(t, RequireAdmin(adminCtx, svc))

		me, err := AuthQuery{Auth: svc}.Me(anonReadCtx)
		require.NoError(t, err)
		assert.False(t, me.Authenticated)
		assert.Equal(t, "read_only", me.Role)
	})

	t.Run("exposes proxy status and synthetic proxy username in AuthStatus and AuthMe", func(t *testing.T) {
		t.Parallel()

		svc := stubGQLAuthService{
			cfg: auth.Config{Enabled: true, Proxy: auth.ProxyConfig{Enabled: true}},
			status: auth.Status{
				Enabled:      true,
				ProxyEnabled: true,
				HasUsers:     true,
			},
		}

		st, statusErr := AuthQuery{Auth: svc}.Status(t.Context())
		require.NoError(t, statusErr)
		assert.True(t, st.Enabled)
		assert.True(t, st.ProxyEnabled)

		proxyCtx := auth.WithIdentity(t.Context(), auth.Identity{
			Authenticated: true,
			AuthMethod:    "proxy",
			Username:      "alice",
			Role:          auth.RoleAdmin,
		})

		me, meErr := AuthQuery{Auth: svc}.Me(proxyCtx)
		require.NoError(t, meErr)
		assert.True(t, me.Authenticated)
		assert.Equal(t, "proxy", me.AuthMethod)
		assert.Equal(t, "alice", me.Username)
		assert.Equal(t, "admin", me.Role)
		assert.Nil(t, me.User)
	})
}
