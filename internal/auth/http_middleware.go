package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	AuthorizationHeader = "Authorization"
	BearerPrefix        = "Bearer "
	APIKeyHeader        = "X-Api-Key"
	APIKeyQueryParam    = "apikey"

	torznabUnauthorizedXML = `<?xml version="1.0" encoding="UTF-8"?>` +
		`<error code="100" description="Incorrect user credentials"></error>`
)

// GinMiddleware resolves the caller's Identity from request credentials and enforces
// endpoint-level access controls when authentication is enabled.
func GinMiddleware(svc Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodOptions || matchesPathPrefix(c.Request.URL.Path, "/webui") {
			c.Next()
			return
		}

		// Use the direct socket peer address so clients cannot spoof trusted
		// proxy CIDRs with X-Forwarded-For or X-Real-IP headers.
		req := Request{
			BearerToken: extractBearerToken(c),
			APIKey:      extractAPIKey(c),
			Headers:     c.Request.Header,
			RemoteAddr:  c.Request.RemoteAddr,
		}

		id, err := svc.Authenticate(c.Request.Context(), req)
		if err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}

		c.Request = c.Request.WithContext(WithIdentity(c.Request.Context(), id))

		if !svc.Config().Enabled {
			c.Next()
			return
		}

		path := c.Request.URL.Path

		switch {
		case matchesPathPrefix(path, "/torznab"):
			if !id.CanRead() {
				c.Data(
					http.StatusUnauthorized,
					"application/xml; charset=utf-8",
					[]byte(torznabUnauthorizedXML),
				)
				c.Abort()

				return
			}

		case matchesPathPrefix(path, "/feeds"):
			if !id.CanRead() {
				c.String(http.StatusUnauthorized, "unauthorized\n")
				c.Abort()

				return
			}

		case matchesPathPrefix(path, "/import"),
			matchesPathPrefix(path, "/metrics"),
			matchesPathPrefix(path, "/debug/pprof"):
			if !id.IsAdmin() {
				if !id.Authenticated {
					c.String(http.StatusUnauthorized, "unauthorized\n")
				} else {
					c.String(http.StatusForbidden, "forbidden\n")
				}

				c.Abort()

				return
			}
		}

		c.Next()
	}
}

func matchesPathPrefix(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func extractBearerToken(c *gin.Context) string {
	authHeader := c.GetHeader(AuthorizationHeader)
	if len(authHeader) <= len(BearerPrefix) {
		return ""
	}

	if !strings.EqualFold(authHeader[:len(BearerPrefix)], BearerPrefix) {
		return ""
	}

	return strings.TrimSpace(authHeader[len(BearerPrefix):])
}

func extractAPIKey(c *gin.Context) string {
	if key := strings.TrimSpace(c.GetHeader(APIKeyHeader)); key != "" {
		return key
	}

	return strings.TrimSpace(c.Query(APIKeyQueryParam))
}

// LogoutHandler revokes the presented Bearer JWT session token (idempotent).
func LogoutHandler(svc Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		if token := extractBearerToken(c); token != "" {
			if err := svc.RevokeToken(c.Request.Context(), token); err != nil {
				c.AbortWithStatus(http.StatusInternalServerError)
				return
			}
		}

		c.Status(http.StatusNoContent)
	}
}
