package auth

import (
	"testing"
	"time"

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
			Iat:      now.Unix(),
			Exp:      now.Add(time.Hour).Unix(),
		})
		require.NoError(t, err)

		claims, err := VerifyToken(secret, tok, now.Add(30*time.Minute))
		require.NoError(t, err)
		assert.Equal(t, "user-1", claims.Sub)
		assert.Equal(t, "alice", claims.Username)
		assert.Equal(t, RoleAdmin, claims.Role)
		assert.Equal(t, "bitmagnet", claims.Iss)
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
}
