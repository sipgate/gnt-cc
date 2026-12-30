package router_test

import (
	"bytes"
	"gnt-cc/config"
	"gnt-cc/router"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

const testMcpKey = "router-test-key"

// setupRouter builds a router against a config with MCP enabled and one
// unreachable (but configured) cluster.
func setupMcpRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	config.SetForTesting(config.Config{
		Bind:                 "127.0.0.1",
		Port:                 8000,
		PublicUrl:            "https://gnt-cc.example.com",
		JwtSigningKey:        "test",
		JwtExpire:            60000000000,
		AuthenticationMethod: config.AuthMethodBuiltin,
		Users:                []config.UserConfig{{Username: "admin", Password: "test"}},
		Clusters: []config.ClusterConfig{{
			Name:     "test",
			Hostname: "127.0.0.1",
			Port:     1, // nothing listens here; tools would error, auth must not
			Username: "u",
			Password: "p",
			SSL:       true,
		}},
		MCP: config.MCPConfig{Enabled: true, ApiKey: testMcpKey},
	})
	engine := gin.New()
	r := router.New(engine)
	r.SetupAPIRoutes()
	return engine
}

func mcpRequest(t *testing.T, engine *gin.Engine, key string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

const initializeRequest = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}`

func TestMcpEndpointRequiresAPIKey(t *testing.T) {
	engine := setupMcpRouter(t)

	// missing key
	rec := mcpRequest(t, engine, "", initializeRequest)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Header().Get("WWW-Authenticate"), `Bearer realm="gnt-cc"`)

	// wrong key
	rec = mcpRequest(t, engine, "wrong-key", initializeRequest)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestMcpEndpointAcceptsInitializeWithKey(t *testing.T) {
	engine := setupMcpRouter(t)
	rec := mcpRequest(t, engine, testMcpKey, initializeRequest)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "gnt-cc")
}

func TestMcpEndpointDisabledWhenConfigDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	config.SetForTesting(config.Config{
		Bind:                 "127.0.0.1",
		PublicUrl:            "https://gnt-cc.example.com",
		JwtSigningKey:        "test",
		JwtExpire:            60000000000,
		AuthenticationMethod: config.AuthMethodBuiltin,
		Users:                []config.UserConfig{{Username: "admin", Password: "test"}},
		Clusters: []config.ClusterConfig{{
			Name: "test", Hostname: "127.0.0.1", Port: 1, Username: "u", Password: "p", SSL: true,
		}},
	})
	engine := gin.New()
	r := router.New(engine)
	r.SetupAPIRoutes()

	rec := mcpRequest(t, engine, testMcpKey, initializeRequest)
	// disabled: the MCP route is not registered; the NoRoute fallback serves
	// the SPA index (200 HTML), never an MCP response. The key requirement is
	// that no MCP handshake succeeds.
	assert.NotContains(t, rec.Header().Get("Content-Type"), "text/event-stream")
	assert.NotContains(t, rec.Body.String(), "gnt-cc")
}
