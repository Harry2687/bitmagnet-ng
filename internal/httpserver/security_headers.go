package httpserver

import "github.com/gin-gonic/gin"

const (
	headerContentTypeOptions = "X-Content-Type-Options"
	headerFrameOptions       = "X-Frame-Options"
	headerReferrerPolicy     = "Referrer-Policy"
	headerPermissionsPolicy  = "Permissions-Policy"
)

func securityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		setHeaderIfAbsent(c, headerContentTypeOptions, "nosniff")
		setHeaderIfAbsent(c, headerFrameOptions, "SAMEORIGIN")
		setHeaderIfAbsent(c, headerReferrerPolicy, "strict-origin-when-cross-origin")
		setHeaderIfAbsent(c, headerPermissionsPolicy, "camera=(), microphone=(), geolocation=()")
		c.Next()
	}
}

func setHeaderIfAbsent(c *gin.Context, key, value string) {
	if c.Writer.Header().Get(key) == "" {
		c.Header(key, value)
	}
}
