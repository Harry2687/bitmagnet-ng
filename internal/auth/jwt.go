package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const jwtIssuer = "bitmagnet"

var (
	errInvalidToken = errors.New("invalid token")
	errExpiredToken = errors.New("token expired")
)

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type Claims struct {
	Sub      string `json:"sub"`
	Username string `json:"username"`
	Role     Role   `json:"role"`
	Iss      string `json:"iss"`
	Jti      string `json:"jti,omitempty"`
	Iat      int64  `json:"iat"`
	IatNano  int64  `json:"iat_nano,omitempty"`
	Exp      int64  `json:"exp"`
}

func SignToken(secret []byte, claims Claims) (string, error) {
	if len(secret) == 0 {
		return "", errors.New("empty jwt secret")
	}

	if claims.Iss == "" {
		claims.Iss = jwtIssuer
	}

	headerBytes, err := json.Marshal(jwtHeader{
		Alg: "HS256",
		Typ: "JWT",
	})
	if err != nil {
		return "", err
	}

	claimsBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) +
		"." +
		base64.RawURLEncoding.EncodeToString(claimsBytes)

	sig := signHS256(secret, signingInput)

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func VerifyToken(secret []byte, token string, now time.Time) (Claims, error) {
	if len(secret) == 0 || token == "" {
		return Claims{}, errInvalidToken
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, errInvalidToken
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, errInvalidToken
	}

	var hdr jwtHeader
	if unmarshalErr := json.Unmarshal(headerBytes, &hdr); unmarshalErr != nil {
		return Claims{}, errInvalidToken
	}

	if hdr.Alg != "HS256" {
		return Claims{}, errInvalidToken
	}

	gotSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Claims{}, errInvalidToken
	}

	signingInput := parts[0] + "." + parts[1]
	expectedSig := signHS256(secret, signingInput)

	if !hmac.Equal(gotSig, expectedSig) {
		return Claims{}, errInvalidToken
	}

	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, errInvalidToken
	}

	var claims Claims
	if unmarshalErr := json.Unmarshal(claimsBytes, &claims); unmarshalErr != nil {
		return Claims{}, errInvalidToken
	}

	if claims.Iss != jwtIssuer {
		return Claims{}, errInvalidToken
	}

	if claims.Sub == "" || claims.Exp <= now.Unix() {
		return Claims{}, errExpiredToken
	}

	return claims, nil
}

func signHS256(secret []byte, signingInput string) []byte {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(signingInput))

	return mac.Sum(nil)
}
