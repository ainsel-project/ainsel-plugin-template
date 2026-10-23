package hub

import (
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// encodeContext renders a context header the way the hub does it: the JSON body
// in base64url without padding.
func encodeContext(t *testing.T, body string) string {
	t.Helper()

	if !json.Valid([]byte(body)) {
		t.Fatalf("test context %q is not valid JSON", body)
	}
	return base64.RawURLEncoding.EncodeToString([]byte(body))
}

// TestCallerFromRequest walks what the hub forwards on an authenticated api or
// mcp request: the context header is there when the caller is a user and absent
// when they are not, and a template must survive both — and survive a header it
// cannot read, rather than answering 500 over a header it does not control.
func TestCallerFromRequest(t *testing.T) {
	tests := []struct {
		name   string
		header string // X-Ainsel-Context, "" leaves the header unset
		// setEmptyHeader distinguishes "header present but empty" from "no
		// header" in the case whose header is "".
		setEmptyHeader bool
		wantOK         bool
		want           Caller
	}{
		{
			name:   "no header means no caller",
			wantOK: false,
		},
		{
			name:           "empty header means no caller",
			header:         "",
			setEmptyHeader: true,
			wantOK:         false,
		},
		{
			name:   "full context",
			header: encodeContext(t, `{"pluginId":"hello-world","kind":"user","sub":"00u1","username":"alice","isAdmin":true,"permissions":["agents:read"],"groups":[{"id":"g1","name":"Platform","role":"member"}],"invocationId":"inv-1"}`),
			wantOK: true,
			want: Caller{
				PluginID:     "hello-world",
				Kind:         "user",
				Sub:          "00u1",
				Username:     "alice",
				IsAdmin:      true,
				Permissions:  []string{"agents:read"},
				Groups:       []Group{{ID: "g1", Name: "Platform", Role: "member"}},
				InvocationID: "inv-1",
			},
		},
		{
			name:   "context with only what the hub always sets",
			header: encodeContext(t, `{"pluginId":"hello-world","kind":"user","sub":"00u1","username":"alice","isAdmin":false,"permissions":[],"groups":[],"invocationId":""}`),
			wantOK: true,
			want: Caller{
				PluginID:    "hello-world",
				Kind:        "user",
				Sub:         "00u1",
				Username:    "alice",
				Permissions: []string{},
				Groups:      []Group{},
			},
		},
		{
			// A header that is not base64url at all — a truncated value, a proxy
			// that re-encoded it — is no caller, not a failure.
			name:   "bad base64",
			header: "not base64 at all!",
			wantOK: false,
		},
		{
			// Padded base64 is not what the hub sends (RawURLEncoding), and a
			// value that decodes to nothing readable is no caller either.
			name:   "base64 with padding",
			header: encodeContext(t, `{"username":"alice"}`) + "==",
			wantOK: false,
		},
		{
			name:   "base64 of something that is not JSON",
			header: base64.RawURLEncoding.EncodeToString([]byte("hello")),
			wantOK: false,
		},
		{
			name:   "json that is not an object",
			header: encodeContext(t, `[1,2,3]`),
			wantOK: false,
		},
		{
			// A field the template has never heard of is not a reason to lose the
			// caller: the platform adds fields, the template does not have to
			// learn about each one to keep working.
			name:   "unknown field is ignored",
			header: encodeContext(t, `{"username":"alice","futureField":{"a":1}}`),
			wantOK: true,
			want:   Caller{Username: "alice"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/hello", nil)
			// Setting the header to "" is not the same as not setting it, and the
			// two cases above cover both: a proxy that forwards an empty context
			// header must read as no caller too.
			if tt.header != "" || tt.setEmptyHeader {
				req.Header.Set("X-Ainsel-Context", tt.header)
			}

			got, ok := CallerFromRequest(req)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v (header %q)", ok, tt.wantOK, tt.header)
			}
			if !ok {
				// The zero value is what a caller that is not there looks like,
				// so a half-decoded caller cannot slip through as "present".
				if !callersEqual(got, Caller{}) {
					t.Errorf("caller = %+v, want the zero value when absent", got)
				}
				return
			}
			if !callersEqual(got, tt.want) {
				t.Errorf("caller = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// callersEqual compares two callers by their encoded form, because a nil slice
// and an empty one read the same to every consumer and should not fail a test
// that only cares about the values.
func callersEqual(got, want Caller) bool {
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	return string(g) == string(w)
}

// TestCredentialFromRequest checks the scoped credential the hub leaves for the
// plugin to call back with: it is the header when the hub minted one and an
// empty string when it did not.
func TestCredentialFromRequest(t *testing.T) {
	tests := []struct {
		name   string
		header string
		set    bool
		want   string
	}{
		{name: "credential present", header: "ainselp_abc", set: true, want: "ainselp_abc"},
		{name: "credential empty", header: "", set: true, want: ""},
		{name: "credential absent", set: false, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/hello", nil)
			if tt.set {
				req.Header.Set("X-Ainsel-Credential", tt.header)
			}
			if got := CredentialFromRequest(req); got != tt.want {
				t.Errorf("credential = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestCallerContext round-trips a caller through the request context, which is
// how a handler reached over MCP gets at it: the MCP transport builds the tool
// context from the HTTP request, so the caller has to ride along on it.
func TestCallerContext(t *testing.T) {
	if _, ok := CallerFromContext(t.Context()); ok {
		t.Error("CallerFromContext on a bare context says there is a caller")
	}

	want := Caller{Username: "alice", Groups: []Group{{ID: "g1", Name: "Platform"}}}
	ctx := WithCaller(t.Context(), want)

	got, ok := CallerFromContext(ctx)
	if !ok {
		t.Fatal("CallerFromContext lost the caller it was given")
	}
	if !callersEqual(got, want) {
		t.Errorf("caller = %+v, want %+v", got, want)
	}

	// Storing a second time replaces the first rather than stacking, so a
	// handler cannot read a caller from a previous request.
	ctx = WithCaller(ctx, Caller{Username: "bob"})
	if got, _ := CallerFromContext(ctx); got.Username != "bob" {
		t.Errorf("caller = %q, want the one stored last", got.Username)
	}
}
