package server

import (
	"encoding/base64"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	plugintemplate "github.com/ainsel-project/ainsel-plugin-template"
	"github.com/ainsel-project/ainsel-plugin-template/internal/hub"
	"github.com/ainsel-project/ainsel-plugin-template/internal/settings"
)

// legacyManifestJSON is the pre-1.2 form of the shipped manifest. The legacy
// routing tests exercise that compatibility path; context_token_test.go uses
// the current 1.2 manifest for the signed-contract tests.
var legacyManifestJSON = []byte(strings.Replace(string(plugintemplate.ManifestJSON), `"pluginApi": "1.2"`, `"pluginApi": "1.1"`, 1))

// testUI is a UI bundle with two assets — one at the root and one in a
// subdirectory — so the /ui/ routes can be checked without a build step.
func testUI() fs.FS {
	return fstest.MapFS{
		"index.js":         &fstest.MapFile{Data: []byte("export const HelloPage = 1")},
		"assets/index.css": &fstest.MapFile{Data: []byte(":root{}")},
	}
}

// TestServerRoutes walks every route the plugin serves, including the ones a
// stranger will probe: a directory must not be listed, and a request aimed at
// the manifest through /ui/ must not end up serving it.
func TestServerRoutes(t *testing.T) {
	h := New(Config{
		ManifestJSON: legacyManifestJSON,
		UI:           testUI(),
		Skills:       testSkills(),
		Version:      "0.1.0",
	})

	tests := []struct {
		name string
		// Fields with a want* of "" leave that part unchecked.
		method       string
		target       string
		header       http.Header // what the hub would have left on the request
		wantStatus   int
		wantBody     string // exact body, for the bytes served as-is
		wantContains string // substring of the body, for everything else
		wantType     string // Content-Type prefix
	}{
		{
			name:       "manifest is served verbatim",
			method:     http.MethodGet,
			target:     "/ainsel-plugin.json",
			wantStatus: http.StatusOK,
			wantBody:   string(legacyManifestJSON),
			wantType:   "application/json",
		},
		{
			name:       "manifest is not served for other methods",
			method:     http.MethodPost,
			target:     "/ainsel-plugin.json",
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "health check",
			method:     http.MethodGet,
			target:     "/healthz",
			wantStatus: http.StatusOK,
			wantBody:   "ok",
		},
		{
			name:         "hello api",
			method:       http.MethodGet,
			target:       "/api/hello",
			header:       http.Header{"X-Ainsel-Credential": {"ainselp_scoped"}},
			wantStatus:   http.StatusOK,
			wantContains: "Hello from hello-world!",
			wantType:     "application/json",
		},
		{
			// The route the console reaches always carries the hub's credential; a
			// request without one is refused rather than answered as the plugin.
			name:         "hello api without a credential",
			method:       http.MethodGet,
			target:       "/api/hello",
			wantStatus:   http.StatusUnauthorized,
			wantContains: `{"error":"missing credential"}`,
			wantType:     "application/json",
		},
		{
			name:       "hello api rejects post",
			method:     http.MethodPost,
			target:     "/api/hello",
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "ui asset",
			method:     http.MethodGet,
			target:     "/ui/index.js",
			wantStatus: http.StatusOK,
			wantBody:   "export const HelloPage = 1",
			wantType:   "text/javascript",
		},
		{
			name:       "nested ui asset",
			method:     http.MethodGet,
			target:     "/ui/assets/index.css",
			wantStatus: http.StatusOK,
			wantBody:   ":root{}",
			wantType:   "text/css",
		},
		{
			name:       "missing ui asset",
			method:     http.MethodGet,
			target:     "/ui/missing.js",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "ui root is not listed",
			method:     http.MethodGet,
			target:     "/ui/",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "ui subdirectory is not listed",
			method:     http.MethodGet,
			target:     "/ui/assets/",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "ui cannot serve the manifest by traversal",
			method:     http.MethodGet,
			target:     "/ui/../ainsel-plugin.json",
			wantStatus: http.StatusNotFound,
		},
		{
			// The hub fetches skills[].path and stores the body as markdown, so
			// the document is served as markdown rather than as sniffed text.
			name:       "skill document",
			method:     http.MethodGet,
			target:     "/skills/guide/SKILL.md",
			wantStatus: http.StatusOK,
			wantBody:   "# guide\n",
			wantType:   "text/markdown; charset=utf-8",
		},
		{
			name:       "missing skill document",
			method:     http.MethodGet,
			target:     "/skills/guide/MISSING.md",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "skills root is not listed",
			method:     http.MethodGet,
			target:     "/skills/",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "skill directory is not listed",
			method:     http.MethodGet,
			target:     "/skills/guide/",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "skills cannot serve the manifest by traversal",
			method:     http.MethodGet,
			target:     "/skills/../ainsel-plugin.json",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "settings without a store are not mounted",
			method:     http.MethodGet,
			target:     "/api/settings",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "unknown path",
			method:     http.MethodGet,
			target:     "/nope",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "mcp without a handler",
			method:     http.MethodPost,
			target:     "/mcp",
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.target, nil)
			for name, values := range tt.header {
				for _, v := range values {
					req.Header.Add(name, v)
				}
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			res := rec.Result()
			if res.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %q, location %q)",
					res.StatusCode, tt.wantStatus, rec.Body.String(), res.Header.Get("Location"))
			}
			if tt.wantBody != "" && rec.Body.String() != tt.wantBody {
				t.Errorf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
			if tt.wantContains != "" && !strings.Contains(rec.Body.String(), tt.wantContains) {
				t.Errorf("body %q does not contain %q", rec.Body.String(), tt.wantContains)
			}
			if tt.wantType != "" && !strings.HasPrefix(res.Header.Get("Content-Type"), tt.wantType) {
				t.Errorf("Content-Type = %q, want prefix %q", res.Header.Get("Content-Type"), tt.wantType)
			}
		})
	}
}

// TestServerMCPRoutesToHandler checks the other side of the /mcp route: once a
// handler is configured it receives the request, whatever the method — the MCP
// streamable-HTTP transport uses GET, POST and DELETE on one path.
func TestServerMCPRoutesToHandler(t *testing.T) {
	reached := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	h := New(Config{
		ManifestJSON: legacyManifestJSON,
		UI:           testUI(),
		MCP:          reached,
		Version:      "0.1.0",
	})

	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			req := httptest.NewRequest(method, "/mcp", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Result().StatusCode != http.StatusAccepted {
				t.Fatalf("status = %d, want %d (body %q)", rec.Result().StatusCode, http.StatusAccepted, rec.Body.String())
			}
		})
	}
}

// TestServerSettingsRoutes checks the mount the other way: with a store configured,
// the settings routes answer — the admin the hub described gets the set, a wrong
// method on the mounted path is still a 405 (the method patterns live on the
// settings sub-mux, which the mount lets through).
func TestServerSettingsRoutes(t *testing.T) {
	h := New(Config{
		ManifestJSON: legacyManifestJSON,
		Version:      "0.1.0",
		Settings:     settings.New("0.1.0"),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	req.Header.Set("X-Ainsel-Credential", "ainselp_scoped")
	req.Header.Set("X-Ainsel-Context", base64.RawURLEncoding.EncodeToString(
		[]byte(`{"username":"admin","isAdmin":true}`)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Result().StatusCode != http.StatusOK {
		t.Fatalf("GET status = %d, want 200 (body %q)", rec.Result().StatusCode, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "personaText") {
		t.Errorf("body does not list the settings fields: %q", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/settings", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Result().StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE status = %d, want 405", rec.Result().StatusCode)
	}
}

// TestServerServesShippedSkill fetches the skill the shipped manifest declares,
// the way the hub does: from this binary, at the declared path. A declaration the
// binary does not answer registers a skill row with a stale body, so the
// document, its media type and the hub's size cap are checked here too — and the
// text itself, because it is the agent's contract for what the tool answers.
func TestServerServesShippedSkill(t *testing.T) {
	h := New(Config{
		ManifestJSON: legacyManifestJSON,
		Skills:       plugintemplate.Skills(),
		Version:      "0.1.0",
	})

	req := httptest.NewRequest(http.MethodGet, "/skills/hello/SKILL.md", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	res := rec.Result()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", res.StatusCode, http.StatusOK, rec.Body.String())
	}
	if want := "text/markdown; charset=utf-8"; res.Header.Get("Content-Type") != want {
		t.Errorf("Content-Type = %q, want %q", res.Header.Get("Content-Type"), want)
	}
	body := rec.Body.String()
	// The hub rejects a body over 64 KiB rather than truncating it, so a skill
	// that grows past the cap is a skill that never registers.
	if len(body) >= 64<<10 {
		t.Errorf("body is %d bytes, want it under the hub's 64 KiB skill cap", len(body))
	}
	// The document is written for the agent that reads it, so it has to name the
	// tool it is about.
	if !strings.Contains(body, "`hello`") {
		t.Errorf("body does not name the `hello` tool: %q", body)
	}

	// And it has to describe the answers the tool really gives: the skill is where an
	// agent learns what comes back, so a skill naming an answer the tool does not give
	// tells agents something is broken when nothing is. The strings below are what
	// internal/mcp and internal/api answer — pinned by their own tests — with the
	// varies-by-call part written as a placeholder, the way the platform's own skill
	// documents spell theirs. Sentences are looked for with the line breaks folded
	// out, because the document is wrapped for reading and an agent reads it whole:
	// a rewrap is not a change to what a sentence says.
	flat := strings.Join(strings.Fields(body), " ")
	for _, want := range []struct {
		what string
		text string
	}{
		{"a name the caller passed", "`Hello, <name>!`"},
		{"an agent's own call, named by its invocation", "`Hello from hello-world! (invocation <id>)`"},
		{"a caller greeted by username", "`Hello, <username>!`"},
		// The bare greeting is what the two above are told apart by, so the skill has
		// to say what it means rather than leave an agent to guess a dropped header.
		{"what the bare greeting means", "no usable invocation id"},
		// A request with no credential is refused on the API rather than answered as
		// the plugin's own identity — the one thing a question about the caller must
		// never get.
		{"a request with no credential", "401"},
		{"the body of that refusal", "missing credential"},
	} {
		if !strings.Contains(flat, want.text) {
			t.Errorf("body does not name the answer for %s (%s): %q", want.what, want.text, body)
		}
	}
}

// TestServerWithoutUI checks that a server built without a UI bundle still
// serves the manifest and health check instead of panicking on a nil fs.FS. The
// same holds for a server without a skill tree: nothing is served under
// /skills/ rather than something half-embedded.
func TestServerWithoutUI(t *testing.T) {
	h := New(Config{ManifestJSON: legacyManifestJSON, Version: "0.1.0"})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Result().StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Result().StatusCode, http.StatusOK)
	}

	req = httptest.NewRequest(http.MethodGet, "/ui/index.js", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Result().StatusCode != http.StatusNotFound {
		t.Errorf("status for /ui/index.js = %d, want %d", rec.Result().StatusCode, http.StatusNotFound)
	}

	req = httptest.NewRequest(http.MethodGet, "/skills/hello/SKILL.md", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Result().StatusCode != http.StatusNotFound {
		t.Errorf("status for /skills/hello/SKILL.md = %d, want %d", rec.Result().StatusCode, http.StatusNotFound)
	}
}

// TestServerHelloUsesHub checks the wiring from the config to the route: the hub
// the server is built with is the one the API calls, so a plugin that configures a
// hub actually gets the invocation it asked for. The request is the one the hub
// proxies: a credential to answer as, and the caller's context.
func TestServerHelloUsesHub(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"invocations":[{"id":"inv-1","agentName":"ops","status":"success","startTime":"2026-05-20T10:00:00Z"}]}`))
	}))
	t.Cleanup(backend.Close)

	h := New(Config{
		ManifestJSON: legacyManifestJSON,
		Version:      "0.1.0",
		Hub:          hub.NewClient(backend.URL),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/hello?agent=ops", nil)
	req.Header.Set("X-Ainsel-Credential", "ainselp_scoped")
	req.Header.Set("X-Ainsel-Context", base64.RawURLEncoding.EncodeToString(
		[]byte(`{"username":"alice","groups":[]}`)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	res := rec.Result()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", res.StatusCode, rec.Body.String())
	}
	for _, want := range []string{`"lastInvocation"`, `"inv-1"`, `"caller"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("body %q does not carry %s", rec.Body.String(), want)
		}
	}
}
