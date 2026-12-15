package auth

import (
	"testing"
	"time"

	lru "github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJWTSignAndVerify(t *testing.T) {
	t.Parallel()

	secret := []byte("super-secret-signing-key-32-bytes")
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	t.Run("signs and verifies valid HS256 token", func(t *testing.T) {
		t.Parallel()

		tok, err := SignToken(secret, Claims{
			Sub:      "user-1",
			Username: "alice",
			Role:     RoleAdmin,
			Jti:      "tok-123",
			Iat:      now.Unix(),
			IatNano:  now.UnixNano(),
			Exp:      now.Add(time.Hour).Unix(),
		})
		require.NoError(t, err)

		claims, err := VerifyToken(secret, tok, now.Add(30*time.Minute))
		require.NoError(t, err)
		assert.Equal(t, "user-1", claims.Sub)
		assert.Equal(t, "alice", claims.Username)
		assert.Equal(t, RoleAdmin, claims.Role)
		assert.Equal(t, "bitmagnet", claims.Iss)
		assert.Equal(t, "tok-123", claims.Jti)
		assert.Equal(t, now.UnixNano(), claims.IatNano)
	})

	t.Run("rejects expired, tampered, or wrong-secret tokens", func(t *testing.T) {
		t.Parallel()

		tok, err := SignToken(secret, Claims{
			Sub:      "user-1",
			Username: "alice",
			Role:     RoleReadOnly,
			Iat:      now.Unix(),
			Exp:      now.Add(time.Minute).Unix(),
		})
		require.NoError(t, err)

		_, err = VerifyToken(secret, tok, now.Add(2*time.Minute))
		require.ErrorIs(t, err, errExpiredToken)

		_, err = VerifyToken([]byte("different-secret"), tok, now)
		require.ErrorIs(t, err, errInvalidToken)

		_, err = VerifyToken(secret, tok+"tampered", now)
		require.ErrorIs(t, err, errInvalidToken)

		wrongIssTok, err := SignToken(secret, Claims{
			Sub:      "user-1",
			Username: "alice",
			Role:     RoleAdmin,
			Iss:      "other-issuer",
			Iat:      now.Unix(),
			Exp:      now.Add(time.Hour).Unix(),
		})
		require.NoError(t, err)

		_, err = VerifyToken(secret, wrongIssTok, now)
		require.ErrorIs(t, err, errInvalidToken)
	})

	t.Run("revokes tokens by jti and advances updated_at monotonically", func(t *testing.T) {
		t.Parallel()

		secretStr := "revocation-test-secret-32-bytes!!"
		svc := &service{
			cfg:           Config{JWTSecret: secretStr, TokenDuration: time.Hour},
			now:           func() time.Time { return now },
			revokedTokens: lru.NewLRU[string, time.Time](32, nil, time.Hour),
		}

		tok, err := SignToken([]byte(secretStr), Claims{
			Sub:      "user-1",
			Username: "alice",
			Role:     RoleAdmin,
			Jti:      "jti-abc",
			Iat:      now.Unix(),
			IatNano:  now.UnixNano(),
			Exp:      now.Add(time.Hour).Unix(),
		})
		require.NoError(t, err)

		key := tokenRevocationKey(Claims{Jti: "jti-abc"}, tok)
		assert.Equal(t, "jti-abc", key)
		assert.False(t, svc.isTokenRevoked(key))

		require.NoError(t, svc.RevokeToken(t.Context(), tok))
		assert.True(t, svc.isTokenRevoked(key))

		// Invalid or empty tokens are ignored cleanly without error.
		require.NoError(t, svc.RevokeToken(t.Context(), ""))
		require.NoError(t, svc.RevokeToken(t.Context(), "not-a-jwt"))

		// Fallback key for legacy tokens without JTI uses SHA-256 hex digest.
		legacyKey := tokenRevocationKey(Claims{}, tok)
		assert.Len(t, legacyKey, 64)

		// Same-second updates advance by 1 microsecond so pre-update tokens fail IatNano checks.
		bumped := nextUpdatedAt(now, now)
		assert.True(t, bumped.After(now))
		assert.Less(t, now.UnixNano(), bumped.UnixNano())
	})
}
