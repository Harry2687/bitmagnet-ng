package auth_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewProxyAuthenticatorValidation(t *testing.T) {
	t.Parallel()

	t.Run("accepts valid CIDRs and bare IPv4/IPv6 addresses", func(t *testing.T) {
		t.Parallel()

		pa, err := auth.NewProxyAuthenticator(auth.ProxyConfig{
			Enabled:        true,
			TrustedProxies: []string{"127.0.0.1", "::1", "10.0.0.0/8", " 172.16.0.1/24 ", ""},
		})
		require.NoError(t, err)
		require.NotNil(t, pa)
	})

	t.Run("rejects invalid CIDR entry", func(t *testing.T) {
		t.Parallel()

		_, err := auth.NewProxyAuthenticator(auth.ProxyConfig{
			Enabled:        true,
			TrustedProxies: []string{"not-an-ip"},
		})
		require.Error(t, err)
	})

	t.Run("rejects invalid default role", func(t *testing.T) {
		t.Parallel()

		_, err := auth.NewProxyAuthenticator(auth.ProxyConfig{
			Enabled:     true,
			DefaultRole: "superuser",
		})
		require.Error(t, err)
	})
}

func TestProxyAuthenticatorExtract(t *testing.T) {
	t.Parallel()

	t.Run("disabled proxy authenticator returns false", func(t *testing.T) {
		t.Parallel()

		pa, err := auth.NewProxyAuthenticator(auth.ProxyConfig{
			Enabled:        false,
			TrustedProxies: []string{"127.0.0.1/32"},
		})
		require.NoError(t, err)

		_, ok := pa.Extract(auth.Request{
			RemoteAddr: "127.0.0.1:41234",
			Headers:    http.Header{"Remote-User": {"alice"}},
		})
		assert.False(t, ok)
	})

	t.Run("fails closed when TrustedProxies is empty", func(t *testing.T) {
		t.Parallel()

		pa, err := auth.NewProxyAuthenticator(auth.ProxyConfig{
			Enabled: true,
		})
		require.NoError(t, err)

		_, ok := pa.Extract(auth.Request{
			RemoteAddr: "127.0.0.1:41234",
			Headers:    http.Header{"Remote-User": {"alice"}},
		})
		assert.False(t, ok)
	})

	t.Run("accepts trusted IPv4, IPv6, and IPv4-mapped IPv6 peers and rejects untrusted peers", func(t *testing.T) {
		t.Parallel()

		pa, err := auth.NewProxyAuthenticator(auth.ProxyConfig{
			Enabled:        true,
			TrustedProxies: []string{"127.0.0.1", "10.0.0.0/8", "::1"},
		})
		require.NoError(t, err)

		for _, addr := range []string{
			"127.0.0.1:9000",
			"10.42.0.5:1234",
			"[::1]:9000",
			"[::ffff:10.1.2.3]:5555",
			"::ffff:127.0.0.1",
		} {
			user, ok := pa.Extract(auth.Request{
				RemoteAddr: addr,
				Headers:    http.Header{"Remote-User": {"  alice  "}},
			})
			assert.True(t, ok, "expected %s to be trusted", addr)
			assert.Equal(t, "alice", user)
		}

		for _, addr := range []string{"", "203.0.113.10:443", "192.168.1.5:8080", "invalid"} {
			_, ok := pa.Extract(auth.Request{
				RemoteAddr: addr,
				Headers:    http.Header{"Remote-User": {"alice"}},
			})
			assert.False(t, ok, "expected %s to be rejected", addr)
		}
	})

	t.Run("supports custom header and rejects invalid usernames", func(t *testing.T) {
		t.Parallel()

		pa, err := auth.NewProxyAuthenticator(auth.ProxyConfig{
			Enabled:        true,
			UserHeader:     "X-Auth-User",
			TrustedProxies: []string{"127.0.0.1/32"},
		})
		require.NoError(t, err)

		user, ok := pa.Extract(auth.Request{
			RemoteAddr: "127.0.0.1:8080",
			Headers:    http.Header{"X-Auth-User": {"bob@example.com"}},
		})
		require.True(t, ok)
		assert.Equal(t, "bob@example.com", user)

		for _, bad := range []string{
			"",
			"   ",
			"bad\x00user",
			"bad\nuser",
			"bad\x7fuser",
			strings.Repeat("a", 256),
		} {
			_, ok = pa.Extract(auth.Request{
				RemoteAddr: "127.0.0.1:8080",
				Headers:    http.Header{"X-Auth-User": {bad}},
			})
			assert.False(t, ok)
		}
	})
}

func TestProxyAuthenticatorResolveRoleAndAuthenticate(t *testing.T) {
	t.Parallel()

	dbAdmin := auth.RoleAdmin
	dbReadOnly := auth.RoleReadOnly

	t.Run("role header overrides other sources and invalid falls back to default", func(t *testing.T) {
		t.Parallel()

		pa, err := auth.NewProxyAuthenticator(auth.ProxyConfig{
			Enabled:        true,
			RoleHeader:     "Remote-Role",
			AdminUsers:     []string{"alice"},
			DefaultRole:    "read_only",
			TrustedProxies: []string{"127.0.0.1"},
		})
		require.NoError(t, err)

		assert.Equal(
			t,
			auth.RoleReadOnly,
			pa.ResolveRole(http.Header{"Remote-Role": {"read_only"}}, "alice", &dbAdmin),
		)
		assert.Equal(
			t,
			auth.RoleAdmin,
			pa.ResolveRole(http.Header{"Remote-Role": {"admin"}}, "bob", &dbReadOnly),
		)
		assert.Equal(
			t,
			auth.RoleReadOnly,
			pa.ResolveRole(http.Header{"Remote-Role": {"invalid_role"}}, "alice", &dbAdmin),
		)
	})

	t.Run("admin users map grants admin case-insensitively", func(t *testing.T) {
		t.Parallel()

		pa, err := auth.NewProxyAuthenticator(auth.ProxyConfig{
			Enabled:        true,
			AdminUsers:     []string{"Alice"},
			TrustedProxies: []string{"127.0.0.1"},
		})
		require.NoError(t, err)

		assert.Equal(t, auth.RoleAdmin, pa.ResolveRole(http.Header{}, "alice", &dbReadOnly))
		assert.Equal(t, auth.RoleReadOnly, pa.ResolveRole(http.Header{}, "bob", nil))
	})

	t.Run("groups header supports delimiters and demotes non-matching DB admin", func(t *testing.T) {
		t.Parallel()

		pa, err := auth.NewProxyAuthenticator(auth.ProxyConfig{
			Enabled:        true,
			GroupsHeader:   "Remote-Groups",
			AdminGroups:    []string{"admins", "Ops-Team"},
			DefaultRole:    "read_only",
			TrustedProxies: []string{"127.0.0.1"},
		})
		require.NoError(t, err)

		assert.Equal(
			t,
			auth.RoleAdmin,
			pa.ResolveRole(http.Header{"Remote-Groups": {"users; ops-team | guests"}}, "bob", &dbReadOnly),
		)
		assert.Equal(
			t,
			auth.RoleAdmin,
			pa.ResolveRole(http.Header{"Remote-Groups": {"users", "ADMINS"}}, "bob", nil),
		)
		assert.Equal(
			t,
			auth.RoleReadOnly,
			pa.ResolveRole(http.Header{"Remote-Groups": {"users, viewers"}}, "bob", &dbAdmin),
		)
	})

	t.Run("falls back to DB role then default role when no role/groups headers set", func(t *testing.T) {
		t.Parallel()

		pa, err := auth.NewProxyAuthenticator(auth.ProxyConfig{
			Enabled:        true,
			DefaultRole:    "admin",
			TrustedProxies: []string{"127.0.0.1"},
		})
		require.NoError(t, err)

		assert.Equal(t, auth.RoleReadOnly, pa.ResolveRole(http.Header{}, "bob", &dbReadOnly))
		assert.Equal(t, auth.RoleAdmin, pa.ResolveRole(http.Header{}, "bob", nil))

		id, ok, authErr := pa.Authenticate(t.Context(), auth.Request{
			RemoteAddr: "127.0.0.1:4444",
			Headers:    http.Header{"Remote-User": {"bob"}},
		})
		require.NoError(t, authErr)
		require.True(t, ok)
		assert.True(t, id.Authenticated)
		assert.Equal(t, "proxy", id.AuthMethod)
		assert.Equal(t, "bob", id.Username)
		assert.Equal(t, auth.RoleAdmin, id.Role)
	})
}

func TestServiceAuthenticateProxy(t *testing.T) {
	t.Parallel()

	t.Run("authenticates trusted proxy request and rejects untrusted peer", func(t *testing.T) {
		t.Parallel()

		svc := auth.NewService(auth.Config{
			Enabled:            true,
			AllowAnonymousRead: true,
			Proxy: auth.ProxyConfig{
				Enabled:        true,
				TrustedProxies: []string{"127.0.0.1/32"},
				AdminUsers:     []string{"alice"},
			},
		}, nil)

		id, err := svc.Authenticate(t.Context(), auth.Request{
			RemoteAddr: "127.0.0.1:41234",
			Headers:    http.Header{"Remote-User": {"alice"}},
		})
		require.NoError(t, err)
		assert.True(t, id.Authenticated)
		assert.Equal(t, "proxy", id.AuthMethod)
		assert.Equal(t, "alice", id.Username)
		assert.Equal(t, auth.RoleAdmin, id.Role)

		anonID, anonErr := svc.Authenticate(t.Context(), auth.Request{
			RemoteAddr: "203.0.113.50:41234",
			Headers:    http.Header{"Remote-User": {"alice"}},
		})
		require.NoError(t, anonErr)
		assert.False(t, anonID.Authenticated)
		assert.Equal(t, auth.RoleReadOnly, anonID.Role)
	})

	t.Run("invalid proxy config fails closed", func(t *testing.T) {
		t.Parallel()

		svc := auth.NewService(auth.Config{
			Enabled: true,
			Proxy: auth.ProxyConfig{
				Enabled:        true,
				TrustedProxies: []string{"bad-cidr"},
			},
		}, nil)

		id, err := svc.Authenticate(t.Context(), auth.Request{
			RemoteAddr: "127.0.0.1:41234",
			Headers:    http.Header{"Remote-User": {"alice"}},
		})
		require.NoError(t, err)
		assert.False(t, id.Authenticated)
		assert.Equal(t, auth.RoleAnonymous, id.Role)
	})
}
