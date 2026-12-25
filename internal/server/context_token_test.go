package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	plugintemplate "github.com/ainsel-project/ainsel-plugin-template"
	"github.com/ainsel-project/ainsel-plugin-template/internal/hub"
	"github.com/ainsel-project/ainsel-plugin-template/internal/settings"
)

func signedServerContextToken(t *testing.T, key *hub.Key, pluginID string, now time.Time, mutate func(jwt.MapClaims)) string {
	t.Helper()
	claims := jwt.MapClaims{
		"iss": hub.ContextTokenIssuer, "aud": pluginID, "exp": now.Add(time.Minute).Unix(),
		"pluginId": pluginID, "kind": "user", "sub": "user-1", "username": "verified-user",
		"isAdmin": true, "permissions": []string{}, "groups": []any{},
	}
	if mutate != nil {
		mutate(claims)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token.Header["kid"] = key.ID
	signed, err := token.SignedString(key.Secret)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func TestSignedContextProtectsAPIAndMCPButNotPublicRoutes(t *testing.T) {
	dir := t.TempDir()
	material := bytes.Repeat([]byte("s"), 32)
	if err := os.WriteFile(filepath.Join(dir, "current"), material, 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := hub.NewKey(material)
	if err != nil {
		t.Fatal(err)
	}
	verifier := hub.NewContextVerifier("hello-world", dir)
	mcpHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caller, ok := hub.CallerFromRequest(r)
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(caller.Username))
	})
	h := New(Config{
		ManifestJSON:    plugintemplate.ManifestJSON,
		MCP:             mcpHandler,
		Version:         "0.1.0",
		Settings:        settings.New("0.1.0"),
		ContextVerifier: verifier,
	})
	now := time.Now()
	token := signedServerContextToken(t, key, "hello-world", now, nil)

	request := func(method, target, tokenValue string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, nil)
		for name, value := range headers {
			req.Header.Set(name, value)
		}
		if tokenValue != "" {
			req.Header.Set(hub.ContextTokenHeader, tokenValue)
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}

	if res := request(http.MethodGet, "/healthz", "", nil); res.Code != http.StatusOK {
		t.Fatalf("public health status = %d", res.Code)
	}
	if res := request(http.MethodGet, "/ainsel-plugin.json", "", nil); res.Code != http.StatusOK {
		t.Fatalf("public manifest status = %d", res.Code)
	}
	if res := request(http.MethodGet, "/api/hello", "", map[string]string{"X-Ainsel-Credential": "scoped"}); res.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned API request status = %d, want 401", res.Code)
	}
	if res := request(http.MethodGet, "/mcp", "", map[string]string{"X-Ainsel-Context": "unsigned"}); res.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned MCP context request status = %d, want 401", res.Code)
	}

	res := request(http.MethodGet, "/api/hello", token, map[string]string{
		"X-Ainsel-Credential": "scoped",
		"X-Ainsel-Context":    "unsigned",
	})
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "verified-user") {
		t.Fatalf("verified API response = %d %q", res.Code, res.Body.String())
	}
	res = request(http.MethodPost, "/mcp", token, nil)
	if res.Code != http.StatusOK || res.Body.String() != "verified-user" {
		t.Fatalf("verified MCP response = %d %q", res.Code, res.Body.String())
	}

	agentToken := signedServerContextToken(t, key, "hello-world", now, func(claims jwt.MapClaims) {
		claims["kind"] = "agent"
		claims["sub"] = "agent:bot"
		claims["username"] = ""
		claims["isAdmin"] = true
	})
	res = request(http.MethodGet, "/api/settings", agentToken, map[string]string{"X-Ainsel-Credential": "scoped"})
	if res.Code != http.StatusForbidden {
		t.Fatalf("agent with forged admin claim status = %d, want 403", res.Code)
	}
}

func TestServerFailsClosedWhenManifestCannotEnableVerifier(t *testing.T) {
	for _, tc := range []struct {
		name     string
		manifest string
	}{
		{name: "malformed manifest", manifest: `{"id":`},
		{name: "invalid plugin api", manifest: `{"id":"hello-world","pluginApi":"invalid","version":"0.1.0"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := New(Config{ManifestJSON: []byte(tc.manifest), Version: "0.1.0"})
			req := httptest.NewRequest(http.MethodGet, "/api/hello", nil)
			req.Header.Set("X-Ainsel-Credential", "scoped")
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", res.Code)
			}
		})
	}
}
