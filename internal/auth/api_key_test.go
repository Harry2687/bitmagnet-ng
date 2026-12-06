package auth

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestAPIKeyTokenRoundTrip(t *testing.T) {
	t.Parallel()

	t.Run("generates, formats, parses, and verifies secret hash", func(t *testing.T) {
		t.Parallel()

		token, prefix, hash, err := GenerateAPIKeySecret()
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(prefix, apiKeyTokenPrefix))
		assert.NotEmpty(t, token)
		assert.True(t, VerifyAPIKeyToken(hash, token))
		assert.False(t, VerifyAPIKeyToken(hash, token+"x"))
		assert.False(t, VerifySecret(hash, token))

		formatted := FormatAPIKeyToken("key-123", token)
		keyID, parsedToken, ok := ParseAPIKeyToken(formatted)
		assert.True(t, ok)
		assert.Equal(t, "key-123", keyID)
		assert.Equal(t, token, parsedToken)
	})

	t.Run("rejects malformed tokens", func(t *testing.T) {
		t.Parallel()

		for _, raw := range []string{"", "not-bm", "bm_", "bm_onlyid", "bm__secret", "bm_id_"} {
			_, _, ok := ParseAPIKeyToken(raw)
			assert.False(t, ok)
		}
	})

	t.Run("verifies legacy bcrypt hashes alongside sha256 hashes", func(t *testing.T) {
		t.Parallel()

		legacyHash, err := bcrypt.GenerateFromPassword([]byte("legacy-secret"), bcrypt.MinCost)
		require.NoError(t, err)
		assert.True(t, VerifyAPIKeyToken(string(legacyHash), "legacy-secret"))
		assert.False(t, VerifyAPIKeyToken(string(legacyHash), "wrong"))
		assert.True(t, VerifySecret(string(legacyHash), "legacy-secret"))
	})
}
