package middleware

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
)

// AccessLog replaces gin.Logger. It runs after the handler chain (so
// the JWT middleware has populated the identity) and writes one line
// per request, column-aligned with the [GNT-CC] RAPI request lines
// (status | duration | request | client | method target):
//
//	[GIN] 2026/12/30 - 13:05:08 | 200 | 259.29ms | request=aB3xK... | 10.0.0.5 | alice | POST "/api/v1/login"
//
// Anonymous requests show "-" as the user. Like gin.Logger it writes
// directly to stdout, independent of the configured logLevel. The
// username comes from the JWT claims rather than the *auth.User
// context value so this package does not depend on auth (which uses
// this package's RequestIDFrom).
func AccessLog() gin.HandlerFunc {
	return AccessLogTo(os.Stdout)
}

func AccessLogTo(out io.Writer) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		raw := c.Request.URL.RawQuery

		c.Next()

		if raw != "" {
			path = path + "?" + raw
		}

		user := "-"
		if claims := jwt.ExtractClaims(c); claims != nil {
			if id, ok := claims["id"].(string); ok && id != "" {
				user = id
			}
		}
		// JWT_PAYLOAD is absent on POST /login (LoginHandler sets no
		// claims in the context), so fall back to the username the
		// Authenticator cached for successful logins
		if user == "-" {
			if v, ok := c.Get("login-username"); ok {
				if name, ok := v.(string); ok {
					user = name
				}
			}
		}

		fmt.Fprintf(out, "[GIN] %s | %3d | %13v | request=%s | %s | %s | %s \"%s\"\n",
			start.Format("2006/01/02 - 15:04:05"),
			c.Writer.Status(),
			time.Since(start).Round(time.Millisecond),
			RequestIDFrom(c),
			c.ClientIP(),
			user,
			c.Request.Method,
			path,
		)
	}
}
