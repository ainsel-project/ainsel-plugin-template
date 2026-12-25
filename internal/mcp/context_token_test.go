package mcp

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/ainsel-project/ainsel-plugin-template/internal/hub"
)

func TestSignedContextReachesHelloTool(t *testing.T) {
	dir := t.TempDir()
	material := bytes.Repeat([]byte("m"), 32)
	if err := os.WriteFile(filepath.Join(dir, "current"), material, 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := hub.NewKey(material)
	if err != nil {
		t.Fatal(err)
	}
	verifier := hub.NewContextVerifier("hello-world", dir)
	now := time.Now()
	claims := jwt.MapClaims{
		"iss": hub.ContextTokenIssuer, "aud": "hello-world", "exp": now.Add(time.Minute).Unix(),
		"pluginId": "hello-world", "kind": "user", "sub": "user-1", "username": "verified-alice",
		"isAdmin": false, "permissions": []string{}, "groups": []any{},
	}
	unsigned := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	unsigned.Header["kid"] = key.ID
	token, err := unsigned.SignedString(key.Secret)
	if err != nil {
		t.Fatal(err)
	}
	header := http.Header{
		hub.ContextTokenHeader:   {token},
		"X-Ainsel-Context":       {"unsigned-context-must-not-win"},
		"X-Ainsel-Invocation-Id": {"unsigned-invocation"},
	}
	server := httptest.NewServer(NewHandler("0.1.0", verifier))
	t.Cleanup(server.Close)
	callWith(t, header, server.URL, 1, "initialize", map[string]any{
		"protocolVersion": "2025-11-25", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "test", "version": "1"},
	})
	msg := callWith(t, header, server.URL, 2, "tools/call", map[string]any{
		"name": "hello", "arguments": map[string]any{},
	})
	if got := textContent(t, msg.Result); got != "Hello, verified-alice!" {
		t.Fatalf("greeting = %q, want verified caller", got)
	}

	agentClaims := jwt.MapClaims{
		"iss": hub.ContextTokenIssuer, "aud": "hello-world", "exp": now.Add(time.Minute).Unix(),
		"pluginId": "hello-world", "kind": "agent", "sub": "agent:bot",
		"invocationId": "inv-1234abcd", "isAdmin": true, "permissions": []string{}, "groups": []any{},
	}
	agentTokenJWT := jwt.NewWithClaims(jwt.SigningMethodHS256, agentClaims)
	agentTokenJWT.Header["kid"] = key.ID
	agentToken, err := agentTokenJWT.SignedString(key.Secret)
	if err != nil {
		t.Fatal(err)
	}
	agentHeader := http.Header{hub.ContextTokenHeader: {agentToken}}
	agentMsg := callWith(t, agentHeader, server.URL, 3, "tools/call", map[string]any{
		"name": "hello", "arguments": map[string]any{},
	})
	if got := textContent(t, agentMsg.Result); got != "Hello from hello-world! (invocation inv-1234abcd)" {
		t.Fatalf("agent greeting = %q, want verified invocation", got)
	}
}
