package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ainsel-project/ainsel-plugin-template/internal/hub"
)

// TestHello checks the greeting the plugin's one API route returns: the agent
// name is used when the caller passes one, and the method restriction comes
// from the route pattern the handler is mounted on — ServeMux answers a POST
// to a "GET …" pattern with 405, so the handler itself stays method-free.
func TestHello(t *testing.T) {
	mux := http.NewServeMux()
	// No hub: the plugin answers on its own, which is how it runs outside the
	// cluster and how every case that is not about the hub behaves.
	mux.HandleFunc("GET /api/hello", Hello("0.1.0", nil))

	tests := []struct {
		name        string
		method      string
		target      string
		wantStatus  int
		wantMessage string
	}{
		{
			name:        "named agent",
			method:      http.MethodGet,
			target:      "/api/hello?agent=builder",
			wantStatus:  http.StatusOK,
			wantMessage: "Hello, builder!",
		},
		{
			name:        "no agent",
			method:      http.MethodGet,
			target:      "/api/hello",
			wantStatus:  http.StatusOK,
			wantMessage: "Hello from hello-world!",
		},
		{
			name:        "empty agent falls back",
			method:      http.MethodGet,
			target:      "/api/hello?agent=",
			wantStatus:  http.StatusOK,
			wantMessage: "Hello from hello-world!",
		},
		{
			name:       "post is rejected",
			method:     http.MethodPost,
			target:     "/api/hello",
			wantStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.target, nil)
			// Every request carries the credential the hub would have minted: the
			// route refuses one that does not, and that is its own test.
			req.Header.Set("X-Ainsel-Credential", "ainselp_scoped")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			res := rec.Result()
			if res.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %q)", res.StatusCode, tt.wantStatus, rec.Body.String())
			}
			if tt.wantMessage == "" {
				return
			}

			gotType := res.Header.Get("Content-Type")
			if ct := "application/json"; gotType != ct {
				t.Errorf("Content-Type = %q, want %q", gotType, ct)
			}

			var body HelloResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decoding body %q: %v", rec.Body.String(), err)
			}
			if body.Message != tt.wantMessage {
				t.Errorf("message = %q, want %q", body.Message, tt.wantMessage)
			}
			if body.Version != "0.1.0" {
				t.Errorf("version = %q, want %q", body.Version, "0.1.0")
			}
		})
	}
}

// aliceContext is the context the hub forwards for an authenticated caller, in
// the shape services/hub writes: base64url without padding around that JSON.
const aliceContext = `{"pluginId":"hello-world","kind":"user","sub":"00u1","username":"alice",` +
	`"isAdmin":true,"permissions":["agents:read"],"groups":[{"id":"g1","name":"Platform","role":"member"}],` +
	`"invocationId":"inv-1"}`

// contextHeader encodes a context body the way the hub does.
func contextHeader(t *testing.T, body string) string {
	t.Helper()

	if !json.Valid([]byte(body)) {
		t.Fatalf("test context %q is not valid JSON", body)
	}
	return base64.RawURLEncoding.EncodeToString([]byte(body))
}

// hubHeaders builds the headers the hub leaves on a request it proxied for a
// user: the context, and the scoped credential to call back with.
func hubHeaders(t *testing.T, contextBody, credential string) http.Header {
	t.Helper()

	h := http.Header{}
	if contextBody != "" {
		h.Set("X-Ainsel-Context", contextHeader(t, contextBody))
	}
	if credential != "" {
		h.Set("X-Ainsel-Credential", credential)
	}
	return h
}

// hubSeen records what the stub hub was asked, so a test can assert that a call
// was made — or, just as often, that one was not.
type hubSeen struct {
	calls atomic.Int64
	auth  string
	path  string
	query url.Values
}

// hubStub stands in for the hub's invocation list.
func hubStub(t *testing.T, status int, body string) (*hub.Client, *hubSeen) {
	t.Helper()

	seen := &hubSeen{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.calls.Add(1)
		seen.auth = r.Header.Get("Authorization")
		seen.path = r.URL.Path
		seen.query = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return hub.NewClient(srv.URL), seen
}

// helloReply is one GET /api/hello answer: the status and headers, and the body
// both as text and as the set of keys it carries — so a test can tell a field
// that is absent from one that is present and empty.
type helloReply struct {
	status int
	header http.Header
	text   string
	keys   map[string]json.RawMessage
}

// value decodes the body into the response the handler documents.
func (r helloReply) value(t *testing.T) HelloResponse {
	t.Helper()

	var got HelloResponse
	if err := json.Unmarshal([]byte(r.text), &got); err != nil {
		t.Fatalf("decoding body %q: %v", r.text, err)
	}
	return got
}

// has reports whether the body carries the key at all.
func (r helloReply) has(key string) bool {
	_, ok := r.keys[key]
	return ok
}

// getHello asks the handler the way the console does, through the hub or not.
func getHello(t *testing.T, client *hub.Client, target string, header http.Header) helloReply {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, target, nil)
	for name, values := range header {
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}
	rec := httptest.NewRecorder()
	Hello("0.1.0", client).ServeHTTP(rec, req)

	res := rec.Result()
	body := rec.Body.String()
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &keys); err != nil {
		t.Fatalf("GET %s: body %q is not a JSON object", target, body)
	}
	return helloReply{status: res.StatusCode, header: res.Header, text: body, keys: keys}
}

// TestHelloMissingCredential is the rule the platform sets for a plugin's API: a
// request the hub minted no credential for has no caller behind it, and the plugin
// does not answer one as itself. The credential is what a question about the
// caller is answered with, so without it there is no greeting to serve — and a
// reply built from the plugin's own identity would read like a caller was there.
// The hub is not asked anything either: there is nothing to authenticate with.
func TestHelloMissingCredential(t *testing.T) {
	tests := []struct {
		name   string
		target string
		header http.Header
	}{
		{
			name:   "no headers at all",
			target: "/api/hello",
			header: http.Header{},
		},
		{
			// A plugin run without a hub in front of it — a curl on localhost — is
			// this request, and gets the same answer as a stranger's.
			name:   "agent named, no credential",
			target: "/api/hello?agent=builder",
			header: http.Header{},
		},
		{
			// A header present but empty is a credential the hub minted none of.
			name:   "empty credential",
			target: "/api/hello",
			header: http.Header{"X-Ainsel-Credential": {""}},
		},
		{
			// A readable caller is still not a caller the plugin may act as: the
			// context says who asked, the credential is what answers as them.
			name:   "context without a credential",
			target: "/api/hello",
			header: hubHeaders(t, aliceContext, ""),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, seen := hubStub(t, http.StatusInternalServerError, `{"error":"should not be called"}`)

			res := getHello(t, client, tt.target, tt.header)
			if res.status != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401 (body %q)", res.status, res.text)
			}
			if got := res.header.Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want %q", got, "application/json")
			}
			if want := `{"error":"missing credential"}`; strings.TrimSpace(res.text) != want {
				t.Errorf("body = %q, want %q", res.text, want)
			}
			if res.has("message") || res.has("caller") || res.has("lastInvocation") {
				t.Errorf("error body %q carries a greeting field, want only the error", res.text)
			}
			if got := seen.calls.Load(); got != 0 {
				t.Errorf("hub was called %d times, want no calls without a credential", got)
			}
		})
	}
}

// TestHelloNoCaller is the run with a credential and no caller forwarded: the
// greeting is served, and every field the hub would fill in from a caller is left
// out rather than served as null or as an empty guest.
func TestHelloNoCaller(t *testing.T) {
	tests := []struct {
		name        string
		target      string
		wantMessage string
	}{
		{
			name:        "no agent",
			target:      "/api/hello",
			wantMessage: "Hello from hello-world!",
		},
		{
			// An agent named is greeted by name; the hub has nothing to say about
			// it, and that is a greeting with less in it rather than a failure.
			name:        "agent named, hub has nothing",
			target:      "/api/hello?agent=builder",
			wantMessage: "Hello, builder!",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, seen := hubStub(t, http.StatusOK, `{"invocations":[]}`)

			res := getHello(t, client, tt.target, hubHeaders(t, "", "ainselp_scoped"))
			if res.status != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body %q)", res.status, res.text)
			}
			if got := res.value(t).Message; got != tt.wantMessage {
				t.Errorf("message = %q, want %q", got, tt.wantMessage)
			}
			if res.has("caller") {
				t.Errorf("body carries caller, want it absent (body %q)", res.text)
			}
			if res.has("lastInvocation") {
				t.Errorf("body carries lastInvocation, want it absent (body %q)", res.text)
			}
			// An empty list is not an invocation to report, so the greeting is all the
			// body carries — and the hub is asked about a named agent, once.
			if res.has("lastInvocation") {
				t.Errorf("body carries lastInvocation, want it absent (body %q)", res.text)
			}
			wantCalls := int64(0)
			if strings.Contains(tt.target, "agent=") {
				wantCalls = 1
			}
			if got := seen.calls.Load(); got != wantCalls {
				t.Errorf("hub was called %d times, want %d", got, wantCalls)
			}
		})
	}
}

// TestHelloCaller checks what the forwarded context does to the greeting: the
// caller is named, and a header the plugin cannot read is treated as no caller at
// all rather than as a failing request — the hub owns that header, and a plugin
// must not 500 over a value it does not control. Every case carries the credential
// the hub would have minted: without it there is no greeting to check at all.
func TestHelloCaller(t *testing.T) {
	tests := []struct {
		name   string
		target string
		// contextBody is the JSON put in X-Ainsel-Context; rawContext goes in as
		// given, for the headers that are not valid context at all.
		contextBody string
		rawContext  string
		wantMessage string
		// wantGroups is checked in the body text, so it covers the difference
		// between null and [] — a console rendering a caller's groups should not
		// have to expect both.
		wantGroups string
	}{
		{
			name:        "caller is greeted by username",
			target:      "/api/hello",
			contextBody: aliceContext,
			wantMessage: "Hello, alice!",
			wantGroups:  `"groups":[{"id":"g1","name":"Platform","role":"member"}]`,
		},
		{
			// An agent named by the caller still wins: the console asked about a
			// specific agent, and the greeting says which one it is about.
			name:        "agent wins over caller",
			target:      "/api/hello?agent=builder",
			contextBody: aliceContext,
			wantMessage: "Hello, builder!",
			wantGroups:  `"groups":[{"id":"g1","name":"Platform","role":"member"}]`,
		},
		{
			// A context with no groups is not a caller with null groups: the
			// console renders them either way.
			name:        "caller without groups has an empty list",
			target:      "/api/hello",
			contextBody: `{"username":"alice"}`,
			wantMessage: "Hello, alice!",
			wantGroups:  `"groups":[]`,
		},
		{
			// A context without a username has no name to greet, so the greeting
			// falls back instead of saying "Hello, !".
			name:        "caller without a username",
			target:      "/api/hello",
			contextBody: `{"sub":"00u1","groups":[]}`,
			wantMessage: "Hello from hello-world!",
			wantGroups:  `"groups":[]`,
		},
		{
			name:        "context that is not base64url",
			target:      "/api/hello",
			rawContext:  "not base64 at all!",
			wantMessage: "Hello from hello-world!",
		},
		{
			name:        "context that is not JSON",
			target:      "/api/hello",
			rawContext:  base64.RawURLEncoding.EncodeToString([]byte("greeting")),
			wantMessage: "Hello from hello-world!",
		},
		{
			// Valid JSON, but not the object the hub sends: the same "no caller"
			// answer as anything else that cannot be read as a caller.
			name:        "context that is not an object",
			target:      "/api/hello",
			rawContext:  base64.RawURLEncoding.EncodeToString([]byte(`[1,2,3]`)),
			wantMessage: "Hello from hello-world!",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, seen := hubStub(t, http.StatusOK, `{"invocations":[]}`)

			header := http.Header{}
			if tt.contextBody != "" {
				header = hubHeaders(t, tt.contextBody, "ainselp_scoped")
			} else if tt.rawContext != "" {
				header = http.Header{
					"X-Ainsel-Context":    {tt.rawContext},
					"X-Ainsel-Credential": {"ainselp_scoped"},
				}
			}

			res := getHello(t, client, tt.target, header)
			if res.status != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body %q)", res.status, res.text)
			}
			if got := res.value(t).Message; got != tt.wantMessage {
				t.Errorf("message = %q, want %q", got, tt.wantMessage)
			}

			// Malformed context is the same as no context; a readable one adds a
			// caller, even when it has no username to greet.
			wantCaller := tt.contextBody != ""
			if got := res.has("caller"); got != wantCaller {
				t.Fatalf("caller present = %v, want %v (body %q)", got, wantCaller, res.text)
			}
			if !wantCaller {
				return
			}
			if !strings.Contains(res.text, tt.wantGroups) {
				t.Errorf("body %q does not carry %s", res.text, tt.wantGroups)
			}
			// No agent named, so nothing to look up — whatever the context says.
			if res.has("lastInvocation") {
				t.Errorf("body carries lastInvocation, want it absent (body %q)", res.text)
			}
			// Only a named agent sends the lookup, and here the credential to make it
			// with is there; the stub's empty list is nothing to report either way.
			wantCalls := int64(0)
			if strings.Contains(tt.target, "agent=") {
				wantCalls = 1
			}
			if got := seen.calls.Load(); got != wantCalls {
				t.Errorf("hub was called %d times, want %d", got, wantCalls)
			}
		})
	}
}

// TestHelloLastInvocation checks the one call the plugin makes back to the hub,
// and what each answer does to the reply: a caller who cannot read the agent gets
// a greeting without the invocation, and a hub that is broken gets a 502 that
// says so and shows nothing of the credential it was using.
func TestHelloLastInvocation(t *testing.T) {
	const row = `{"invocations":[{"id":"inv-1","agentName":"ops","status":"success","startTime":"2026-05-20T10:00:00Z"}],"total":1}`

	tests := []struct {
		name   string
		client func(t *testing.T) *hub.Client
		// wantStatus is the status of the reply, wantInvocation whether the body
		// carries the invocation it was asked for.
		wantStatus     int
		wantInvocation bool
		wantError      bool
	}{
		{
			name: "hub answers",
			client: func(t *testing.T) *hub.Client {
				client, _ := hubStub(t, http.StatusOK, row)
				return client
			},
			wantStatus:     http.StatusOK,
			wantInvocation: true,
		},
		{
			// The caller cannot read that agent. The greeting stands, the
			// invocation is left out — a 403 from the hub is not an error the
			// console should see as a broken plugin.
			name: "hub says the caller may not read it",
			client: func(t *testing.T) *hub.Client {
				client, _ := hubStub(t, http.StatusForbidden, `{"error":"forbidden"}`)
				return client
			},
			wantStatus:     http.StatusOK,
			wantInvocation: false,
		},
		{
			name: "hub has no such agent",
			client: func(t *testing.T) *hub.Client {
				client, _ := hubStub(t, http.StatusNotFound, `{"error":"not found"}`)
				return client
			},
			wantStatus:     http.StatusOK,
			wantInvocation: false,
		},
		{
			name: "hub is broken",
			client: func(t *testing.T) *hub.Client {
				client, _ := hubStub(t, http.StatusInternalServerError, `{"error":"boom"}`)
				return client
			},
			wantStatus: http.StatusBadGateway,
			wantError:  true,
		},
		{
			// Any other answer from the hub is a failure to answer, not a caller
			// who may not see: 400 would be a bug in the plugin.
			name: "hub rejects the request",
			client: func(t *testing.T) *hub.Client {
				client, _ := hubStub(t, http.StatusBadRequest, `{"error":"bad request"}`)
				return client
			},
			wantStatus: http.StatusBadGateway,
			wantError:  true,
		},
		{
			name: "hub answers with something that is not JSON",
			client: func(t *testing.T) *hub.Client {
				client, _ := hubStub(t, http.StatusOK, `<html>gateway</html>`)
				return client
			},
			wantStatus: http.StatusBadGateway,
			wantError:  true,
		},
		{
			name: "hub is not there",
			client: func(t *testing.T) *hub.Client {
				// Nothing listens on port 1, so the request fails outright.
				return hub.NewClient("http://127.0.0.1:1")
			},
			wantStatus: http.StatusBadGateway,
			wantError:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := getHello(t, tt.client(t), "/api/hello?agent=ops", hubHeaders(t, aliceContext, "ainselp_scoped"))

			if res.status != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %q)", res.status, tt.wantStatus, res.text)
			}
			if got := res.header.Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want %q", got, "application/json")
			}
			// The credential is a token, and a 502 body goes to the console.
			if strings.Contains(res.text, "ainselp_scoped") {
				t.Errorf("body %q leaks the credential", res.text)
			}

			if tt.wantError {
				if res.has("message") || res.has("caller") || res.has("lastInvocation") {
					t.Errorf("error body %q carries a greeting field, want only the error", res.text)
				}
				if want := `{"error":"hub unavailable"}`; strings.TrimSpace(res.text) != want {
					t.Errorf("body = %q, want %q", res.text, want)
				}
				return
			}

			if got := res.has("lastInvocation"); got != tt.wantInvocation {
				t.Fatalf("lastInvocation present = %v, want %v (body %q)", got, tt.wantInvocation, res.text)
			}
			if !tt.wantInvocation {
				// The greeting stands on its own: what the hub would have added
				// is the only thing missing.
				if got := res.value(t).Message; got != "Hello, ops!" {
					t.Errorf("message = %q, want %q", got, "Hello, ops!")
				}
				return
			}

			var body struct {
				LastInvocation hub.Invocation `json:"lastInvocation"`
			}
			if err := json.Unmarshal([]byte(res.text), &body); err != nil {
				t.Fatalf("decoding body %q: %v", res.text, err)
			}
			want := hub.Invocation{ID: "inv-1", AgentName: "ops", Status: "success", StartTime: "2026-05-20T10:00:00Z"}
			if body.LastInvocation != want {
				t.Errorf("lastInvocation = %+v, want %+v", body.LastInvocation, want)
			}
		})
	}
}

// TestHelloCallsHubTheRightWay checks the call the handler makes: the credential
// it was handed goes out as the bearer token, and the agent in the query is the
// one that was named.
func TestHelloCallsHubTheRightWay(t *testing.T) {
	client, seen := hubStub(t, http.StatusOK,
		`{"invocations":[{"id":"inv-1","agentName":"ops","status":"running","startTime":"2026-05-20T10:00:00Z"}]}`)

	res := getHello(t, client, "/api/hello?agent=ops", hubHeaders(t, aliceContext, "ainselp_scoped"))
	if res.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", res.status, res.text)
	}

	if got := seen.calls.Load(); got != 1 {
		t.Fatalf("hub was called %d times, want 1", got)
	}
	if want := "Bearer ainselp_scoped"; seen.auth != want {
		t.Errorf("Authorization = %q, want %q", seen.auth, want)
	}
	if want := "/api/v1/invocations"; seen.path != want {
		t.Errorf("path = %q, want %q", seen.path, want)
	}
	if got := seen.query.Get("agent"); got != "ops" {
		t.Errorf("query agent = %q, want %q", got, "ops")
	}
	if got := seen.query.Get("limit"); got != "1" {
		t.Errorf("query limit = %q, want %q", got, "1")
	}
}

// TestHelloSkipsHub checks the two ways the lookup does not happen even with a
// credential to make it with, each of which still has to answer 200 with a
// greeting: no hub configured at all, and no agent to ask about. (No credential is
// not one of them — that request never reaches the greeting at all.)
func TestHelloSkipsHub(t *testing.T) {
	tests := []struct {
		name   string
		target string
		header http.Header
		client bool // false leaves the server with no hub configured
	}{
		{
			name:   "no hub configured",
			target: "/api/hello?agent=ops",
			header: hubHeaders(t, aliceContext, "ainselp_scoped"),
			client: false,
		},
		{
			name:   "no agent named",
			target: "/api/hello",
			header: hubHeaders(t, aliceContext, "ainselp_scoped"),
			client: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var client *hub.Client
			seen := &hubSeen{}
			if tt.client {
				var hits *hubSeen
				client, hits = hubStub(t, http.StatusInternalServerError, `{"error":"should not be called"}`)
				seen = hits
			}

			res := getHello(t, client, tt.target, tt.header)
			if res.status != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body %q)", res.status, res.text)
			}
			if res.has("lastInvocation") {
				t.Errorf("body carries lastInvocation, want it absent (body %q)", res.text)
			}
			if got := seen.calls.Load(); got != 0 {
				t.Errorf("hub was called %d times, want no calls", got)
			}
		})
	}
}
