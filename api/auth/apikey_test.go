package auth_test

import (
	"gnt-cc/auth"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func checkRequest(t *testing.T, header http.Header, apiKey string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header = header
	handler := auth.RequireAPIKey(apiKey)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAPIKeyAcceptedAsBearer(t *testing.T) {
	assert.Equal(t, http.StatusOK, checkRequest(t, http.Header{"Authorization": []string{"Bearer secret-key"}}, "secret-key").Code)
}

func TestAPIKeyAcceptedAsLowercaseBearer(t *testing.T) {
	assert.Equal(t, http.StatusOK, checkRequest(t, http.Header{"Authorization": []string{"bearer secret-key"}}, "secret-key").Code)
}

func TestAPIKeyAcceptedAsRawAuthorizationHeader(t *testing.T) {
	assert.Equal(t, http.StatusOK, checkRequest(t, http.Header{"Authorization": []string{"secret-key"}}, "secret-key").Code)
}

func TestAPIKeyAcceptedAsXApiKeyHeader(t *testing.T) {
	assert.Equal(t, http.StatusOK, checkRequest(t, http.Header{"X-Api-Key": []string{"secret-key"}}, "secret-key").Code)
}

func TestAPIKeyRejectedWhenWrongOrMissing(t *testing.T) {
	cases := map[string]http.Header{
		"wrong bearer":   {"Authorization": []string{"Bearer wrong"}},
		"wrong raw":      {"Authorization": []string{"wrong"}},
		"wrong x-api":    {"X-Api-Key": []string{"wrong"}},
		"empty bearer":   {"Authorization": []string{"Bearer "}},
		"missing header": {},
	}
	for name, header := range cases {
		rec := checkRequest(t, header, "secret-key")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, name)
		assert.Contains(t, rec.Header().Get("WWW-Authenticate"), `Bearer realm="gnt-cc"`, name)
	}
}

func TestAPIKeyEmptyConfiguredKeyRejectsEverything(t *testing.T) {
	rec := checkRequest(t, http.Header{"Authorization": []string{"Bearer "}}, "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}
