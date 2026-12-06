package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const (
	apiKeyTokenPrefix  = "bm_"
	apiKeySecretBytes  = 32
	apiKeyPrefixLen    = 8
	apiKeySHA256Prefix = "sha256$"
)

func GenerateAPIKeySecret() (token, keyPrefix, digest string, err error) {
	raw := make([]byte, apiKeySecretBytes)
	if _, readErr := rand.Read(raw); readErr != nil {
		return "", "", "", fmt.Errorf("failed to generate api key token: %w", readErr)
	}

	token = base64.RawURLEncoding.EncodeToString(raw)

	sum := sha256.Sum256([]byte(token))
	digest = apiKeySHA256Prefix + hex.EncodeToString(sum[:])

	prefixLen := min(len(token), apiKeyPrefixLen)
	keyPrefix = apiKeyTokenPrefix + token[:prefixLen]

	return token, keyPrefix, digest, nil
}

func FormatAPIKeyToken(keyID, token string) string {
	return apiKeyTokenPrefix + keyID + "_" + token
}

func ParseAPIKeyToken(raw string) (keyID, token string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, apiKeyTokenPrefix) {
		return "", "", false
	}

	rest := strings.TrimPrefix(trimmed, apiKeyTokenPrefix)

	sep := strings.IndexByte(rest, '_')
	if sep <= 0 || sep >= len(rest)-1 {
		return "", "", false
	}

	return rest[:sep], rest[sep+1:], true
}

func VerifySecret(hash, secret string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(secret)) == nil
}

// VerifyAPIKeyToken validates high-entropy generated API key tokens using SHA-256,
// falling back to bcrypt for legacy keys hashed before the sha256$ prefix was introduced.
func VerifyAPIKeyToken(storedHash, token string) bool {
	if strings.HasPrefix(storedHash, apiKeySHA256Prefix) {
		expectedHex := strings.TrimPrefix(storedHash, apiKeySHA256Prefix)
		sum := sha256.Sum256([]byte(token))
		actualHex := hex.EncodeToString(sum[:])

		return subtle.ConstantTimeCompare([]byte(expectedHex), []byte(actualHex)) == 1
	}

	return bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(token)) == nil
}
