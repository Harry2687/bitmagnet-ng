package auth

import (
	"strings"
	"testing"
	"time"

	lru "github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestAPIKeyTokenRoundTrip(t *testing.T) {
	t.Parallel()

	t.Run("generates, formats, parses, and verifies secret hash", func(t *testing.T) {
		t.Parallel()

		secret, prefix, hash, err := GenerateAPIKeySecret()
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(prefix, apiKeyTokenPrefix))
		assert.NotEmpty(t, secret)
		assert.True(t, VerifySecret(hash, secret))
		assert.False(t, VerifySecret(hash, secret+"x"))

		token := FormatAPIKeyToken("key-123", secret)
		keyID, parsedSecret, ok := ParseAPIKeyToken(token)
		assert.True(t, ok)
		assert.Equal(t, "key-123", keyID)
		assert.Equal(t, secret, parsedSecret)
	})

	t.Run("rejects malformed tokens", func(t *testing.T) {
		t.Parallel()

		for _, raw := range []string{"", "not-bm", "bm_", "bm_onlyid", "bm__secret", "bm_id_"} {
			_, _, ok := ParseAPIKeyToken(raw)
			assert.False(t, ok)
		}
	})

	t.Run("caches verified API keys and rejects wrong secrets or rotated hashes", func(t *testing.T) {
		t.Parallel()

		hashBytes, err := bcrypt.GenerateFromPassword([]byte("key-secret-1"), bcrypt.MinCost)
		require.NoError(t, err)

		hash1 := string(hashBytes)
		svc := &service{
			verifiedAPIKeys: lru.NewLRU[string, cachedAPIKey](16, nil, time.Minute),
		}

		assert.True(t, svc.verifyAPIKey("k1", hash1, "key-secret-1"))
		assert.False(t, svc.verifyAPIKey("k1", hash1, "wrong-secret"))
		assert.True(t, svc.verifyAPIKey("k1", hash1, "key-secret-1"))

		// Changing the stored hash must invalidate cached acceptance for the old secret.
		rotatedHashBytes, err := bcrypt.GenerateFromPassword([]byte("key-secret-2"), bcrypt.MinCost)
		require.NoError(t, err)

		hash2 := string(rotatedHashBytes)
		assert.False(t, svc.verifyAPIKey("k1", hash2, "key-secret-1"))
		assert.True(t, svc.verifyAPIKey("k1", hash2, "key-secret-2"))
	})
}
