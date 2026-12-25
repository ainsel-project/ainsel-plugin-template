package hub

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func testContextKey(t *testing.T, material string) *Key {
	t.Helper()
	key, err := NewKey([]byte(material))
	if err != nil {
		t.Fatalf("NewKey: %v", err)
	}
	return key
}

func signTestContextToken(t *testing.T, pluginID string, key *Key, now time.Time, mutate func(jwt.MapClaims)) string {
	t.Helper()
	claims := jwt.MapClaims{
		"iss":         ContextTokenIssuer,
		"aud":         pluginID,
		"exp":         now.Add(time.Minute).Unix(),
		"pluginId":    pluginID,
		"kind":        "user",
		"sub":         "user-1",
		"username":    "alice",
		"isAdmin":     true,
		"permissions": []string{"invocations:read"},
		"groups":      []map[string]any{{"id": "g1", "name": "Team", "role": "admin"}},
	}
	if mutate != nil {
		mutate(claims)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token.Header["kid"] = key.ID
	signed, err := token.SignedString(key.Secret)
	if err != nil {
		t.Fatalf("SignedString: %v", err)
	}
	return signed
}

func writeTestKey(t *testing.T, dir, name, material string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(material), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestContextVerifierVerifiesClaimsAndAudience(t *testing.T) {
	dir := t.TempDir()
	current := bytes.Repeat([]byte("c"), 32)
	writeTestKey(t, dir, "current", string(current))
	verifier := NewContextVerifier("hello-world", dir)
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	verifier.now = func() time.Time { return fixed }
	key := testContextKey(t, string(current))
	token := signTestContextToken(t, "hello-world", key, fixed, nil)

	caller, err := verifier.Verify(token)
	if err != nil {
		t.Fatalf("Verify valid token: %v", err)
	}
	if caller.Username != "alice" || !caller.IsAdmin || caller.Groups[0].Role != "admin" || caller.Permissions[0] != "invocations:read" {
		t.Fatalf("verified claims were not preserved: %+v", caller)
	}

	for name, mutate := range map[string]func(jwt.MapClaims){
		"audience":  func(claims jwt.MapClaims) { claims["aud"] = "another-plugin" },
		"plugin id": func(claims jwt.MapClaims) { claims["pluginId"] = "another-plugin" },
		"issuer":    func(claims jwt.MapClaims) { claims["iss"] = "not-the-hub" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := signTestContextToken(t, "hello-world", key, fixed, mutate)
			if _, err := verifier.Verify(bad); err == nil {
				t.Fatal("token with invalid claims verified")
			}
		})
	}
}

func TestContextVerifierRejectsExpiredAndWrongAlgorithm(t *testing.T) {
	dir := t.TempDir()
	material := bytes.Repeat([]byte("k"), 32)
	writeTestKey(t, dir, "current", string(material))
	verifier := NewContextVerifier("hello-world", dir)
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	verifier.now = func() time.Time { return fixed }
	key := testContextKey(t, string(material))

	expired := signTestContextToken(t, "hello-world", key, fixed, func(claims jwt.MapClaims) {
		claims["exp"] = fixed.Add(-6 * time.Second).Unix()
	})
	if _, err := verifier.Verify(expired); err == nil {
		t.Fatal("expired token verified")
	}
	withinSkew := signTestContextToken(t, "hello-world", key, fixed, func(claims jwt.MapClaims) {
		claims["exp"] = fixed.Add(-2 * time.Second).Unix()
	})
	if _, err := verifier.Verify(withinSkew); err != nil {
		t.Fatalf("token inside clock skew rejected: %v", err)
	}

	wrongAlgorithm := jwt.NewWithClaims(jwt.SigningMethodHS384, jwt.MapClaims{
		"iss": ContextTokenIssuer, "aud": "hello-world", "exp": fixed.Add(time.Minute).Unix(),
		"pluginId": "hello-world", "kind": "user", "sub": "user-1",
	})
	wrongAlgorithm.Header["kid"] = key.ID
	wrong, err := wrongAlgorithm.SignedString(key.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(wrong); err == nil {
		t.Fatal("token using the wrong HMAC algorithm verified")
	}
}

func TestContextVerifierReloadsRotationKeys(t *testing.T) {
	dir := t.TempDir()
	oldMaterial := bytes.Repeat([]byte("o"), 32)
	newMaterial := bytes.Repeat([]byte("n"), 32)
	writeTestKey(t, dir, "current", string(oldMaterial))
	verifier := NewContextVerifier("hello-world", dir)
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	verifier.now = func() time.Time { return fixed }
	oldKey := testContextKey(t, string(oldMaterial))
	oldToken := signTestContextToken(t, "hello-world", oldKey, fixed, nil)
	if _, err := verifier.Verify(oldToken); err != nil {
		t.Fatalf("initial token rejected: %v", err)
	}

	// No verifier restart: rotate current and retain the old key as previous.
	writeTestKey(t, dir, "current", string(newMaterial))
	writeTestKey(t, dir, "previous", string(oldMaterial))
	if _, err := verifier.Verify(oldToken); err != nil {
		t.Fatalf("previous key was not accepted after rotation: %v", err)
	}
	newKey := testContextKey(t, string(newMaterial))
	newToken := signTestContextToken(t, "hello-world", newKey, fixed, nil)
	if _, err := verifier.Verify(newToken); err != nil {
		t.Fatalf("new current key was not loaded: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "previous")); err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(oldToken); err == nil {
		t.Fatal("old key still verified after previous was removed")
	}
}

func TestContextVerifierWrapRejectsUnsignedAndStagesVerifiedCaller(t *testing.T) {
	dir := t.TempDir()
	material := bytes.Repeat([]byte("m"), 32)
	writeTestKey(t, dir, "current", string(material))
	verifier := NewContextVerifier("hello-world", dir)
	key := testContextKey(t, string(material))
	now := time.Now()
	token := signTestContextToken(t, "hello-world", key, now, nil)

	var gotCaller Caller
	var gotLegacy string
	handler := verifier.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCaller, _ = CallerFromRequest(r)
		gotLegacy = r.Header.Get(contextHeader)
		w.WriteHeader(http.StatusNoContent)
	}))

	request := httptest.NewRequest(http.MethodGet, "/api/hello", nil)
	request.Header.Set(contextHeader, "unsigned")
	request.Header.Set(ContextTokenHeader, token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("valid request status = %d", response.Code)
	}
	if gotCaller.Username != "alice" || gotLegacy != "" {
		t.Fatalf("verified caller/header staging = %+v, legacy %q", gotCaller, gotLegacy)
	}

	for _, tc := range []struct {
		name   string
		token  string
		header string
	}{
		{name: "missing"},
		{name: "malformed", token: "not-a-jwt"},
		{name: "unsigned only", header: "unsigned"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/hello", nil)
			if tc.header != "" {
				req.Header.Set(contextHeader, tc.header)
			}
			if tc.token != "" {
				req.Header.Set(ContextTokenHeader, tc.token)
			}
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", res.Code)
			}
		})
	}
}

func TestContextVerifierAcceptsPluginCaller(t *testing.T) {
	dir := t.TempDir()
	material := bytes.Repeat([]byte("p"), 32)
	writeTestKey(t, dir, "current", string(material))
	verifier := NewContextVerifier("hello-world", dir)
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	verifier.now = func() time.Time { return fixed }
	key := testContextKey(t, string(material))
	token := signTestContextToken(t, "hello-world", key, fixed, func(claims jwt.MapClaims) {
		claims["kind"] = "plugin"
		claims["sub"] = "plugin:hello-world"
		claims["username"] = ""
		claims["isAdmin"] = true
	})

	caller, err := verifier.Verify(token)
	if err != nil {
		t.Fatalf("plugin caller token rejected: %v", err)
	}
	if caller.Kind != "plugin" || caller.Sub != "plugin:hello-world" || caller.IsAdmin {
		t.Fatalf("plugin caller claims = %+v", caller)
	}
}
