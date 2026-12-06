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

func GenerateAPIKeySecret() (secret, keyPrefix, secretHash string, err error) {
	raw := make([]byte, apiKeySecretBytes)
	if _, readErr := rand.Read(raw); readErr != nil {
		return "", "", "", fmt.Errorf("failed to generate api key secret: %w", readErr)
	}

	secret = base64.RawURLEncoding.EncodeToString(raw)

	sum := sha256.Sum256([]byte(secret))
	secretHash = apiKeySHA256Prefix + hex.EncodeToString(sum[:])

	prefixLen := min(len(secret), apiKeyPrefixLen)
	keyPrefix = apiKeyTokenPrefix + secret[:prefixLen]

	return secret, keyPrefix, secretHash, nil
}

func FormatAPIKeyToken(keyID, secret string) string {
	return apiKeyTokenPrefix + keyID + "_" + secret
}

func ParseAPIKeyToken(raw string) (keyID, secret string, ok bool) {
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

// VerifyAPIKeySecret validates high-entropy generated API key tokens using SHA-256,
// falling back to bcrypt for legacy keys hashed before the sha256$ prefix was introduced.
func VerifyAPIKeySecret(hash, apiKeySecret string) bool {
	if strings.HasPrefix(hash, apiKeySHA256Prefix) {
		expectedHex := strings.TrimPrefix(hash, apiKeySHA256Prefix)
		sum := sha256.Sum256([]byte(apiKeySecret))
		actualHex := hex.EncodeToString(sum[:])

		return subtle.ConstantTimeCompare([]byte(expectedHex), []byte(actualHex)) == 1
	}

	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(apiKeySecret)) == nil
}
