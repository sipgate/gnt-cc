package auth

import "net/http"

// CheckAPIKey reports whether the request carries the given MCP API key.
// Accepted forms: "Authorization: Bearer <key>" (case-insensitive scheme),
// "Authorization: <key>", or "X-Api-Key: <key>".
func CheckAPIKey(r *http.Request, apiKey string) bool {
	if apiKey == "" {
		return false
	}

	authHeader := r.Header.Get("Authorization")
	if authHeader != "" {
		value := authHeader
		if len(authHeader) > 7 && (authHeader[:7] == "Bearer " || authHeader[:7] == "bearer ") {
			value = authHeader[7:]
		}
		if constantTimeCompare(value, apiKey) {
			return true
		}
	}

	return constantTimeCompare(r.Header.Get("X-Api-Key"), apiKey)
}

// RequireAPIKey returns an http.Handler middleware that rejects requests
// without the given key (401 + WWW-Authenticate).
func RequireAPIKey(apiKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !CheckAPIKey(r, apiKey) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="gnt-cc"`)
				http.Error(w, "invalid or missing MCP API key", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
