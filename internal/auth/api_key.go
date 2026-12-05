package auth

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const (
	apiKeyTokenPrefix = "bm_"
	apiKeySecretBytes = 32
	apiKeyPrefixLen   = 8
)

func GenerateAPIKeySecret() (secret, keyPrefix, secretHash string, err error) {
	raw := make([]byte, apiKeySecretBytes)
	if _, readErr := rand.Read(raw); readErr != nil {
		return "", "", "", fmt.Errorf("failed to generate api key secret: %w", readErr)
	}

	secret = base64.RawURLEncoding.EncodeToString(raw)

	hashBytes, hashErr := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if hashErr != nil {
		return "", "", "", fmt.Errorf("failed to hash api key secret: %w", hashErr)
	}

	prefixLen := min(len(secret), apiKeyPrefixLen)
	keyPrefix = apiKeyTokenPrefix + secret[:prefixLen]

	return secret, keyPrefix, string(hashBytes), nil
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
