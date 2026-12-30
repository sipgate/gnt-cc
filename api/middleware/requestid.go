package middleware

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"fmt"
	"strings"
	"time"

	"gnt-cc/rapi_client"

	"github.com/gin-gonic/gin"
)

// RequestIDHeader is the header the ID is echoed back in, so clients
// can correlate their side with the logs.
const RequestIDHeader = "X-Request-ID"

// requestIDKeyStr is the gin context key RequestID stores the ID under.
const requestIDKeyStr = "gnt-cc-request-id"

// RequestID assigns every request a fresh, server-generated
// correlation ID: 128 bits of crypto/rand, base32-encoded (26 chars).
// Collisions are negligible within any practical log-retention window
// (24h+). The ID is stored in the gin context (middleware.RequestIDFrom)
// and echoed back in the response header.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := newRequestID()

		c.Set(requestIDKeyStr, id)
		c.Header(RequestIDHeader, id)
		c.Next()
	}
}

func newRequestID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		// crypto/rand never fails on Linux; fall back to a timestamp-
		// based ID so a request never lacks one
		return fmt.Sprintf("t%d", time.Now().UnixNano())
	}
	// base32 without padding: 26 chars, no risk of quoting issues
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf[:]))
}

// RequestIDFrom returns the request ID stored in the context, or "".
func RequestIDFrom(c *gin.Context) string {
	if v, ok := c.Get(requestIDKeyStr); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// RAPIContext returns the request's context tagged with its request
// ID, ready to be passed down to the RAPI client: outgoing backend
// calls then log request=<id> and correlate with the access log.
// Falls back to context.Background() when the gin context carries no
// request (gin.CreateTestContext in tests).
func RAPIContext(c *gin.Context) context.Context {
	if c.Request == nil {
		return context.Background()
	}
	return rapi_client.WithRequestID(c.Request.Context(), RequestIDFrom(c))
}
