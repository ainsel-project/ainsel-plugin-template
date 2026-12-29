package hub

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestNewClient checks the two states the hub can be in for a plugin: there is
// one to talk to, or there is not. An empty HUB_URL — a plugin run on its own,
// outside the cluster — gives no client at all, which is how every caller learns
// to skip the call instead of failing.
func TestNewClient(t *testing.T) {
	if c := NewClient(""); c != nil {
		t.Errorf("NewClient(\"\") = %+v, want nil (hub calls disabled)", c)
	}

	c := NewClient("http://hub:8080")
	if c == nil {
		t.Fatal("NewClient with a base URL returned nil")
	}
	if c.BaseURL != "http://hub:8080" {
		t.Errorf("BaseURL = %q, want %q", c.BaseURL, "http://hub:8080")
	}
	if c.HTTP == nil {
		t.Fatal("HTTP is nil, want a client")
	}
	// A plugin's request is on the hub's hot path: a hung hub has to give up on
	// its own, because nothing else is going to cancel the call.
	if want := 10 * time.Second; c.HTTP.Timeout != want {
		t.Errorf("HTTP.Timeout = %s, want %s", c.HTTP.Timeout, want)
	}
}

// recordedRequest is what the fake hub saw, so the test can assert on the call
// rather than only on the answer.
type recordedRequest struct {
	auth  string
	path  string
	query url.Values
}

// hubStub answers with the body and status the case asked for and records the
// request it answered.
func hubStub(t *testing.T, status int, body string) (*Client, *recordedRequest) {
	t.Helper()

	rec := &recordedRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.auth = r.Header.Get("Authorization")
		rec.path = r.URL.Path
		rec.query = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return NewClient(srv.URL), rec
}

// TestGetJSON checks the call the plugin makes back to the hub: the credential
// goes out as a bearer token, the path and query arrive as given, and a 2xx body
// is decoded into the caller's type.
func TestGetJSON(t *testing.T) {
	c, rec := hubStub(t, http.StatusOK, `{"value":"hi"}`)

	var out struct {
		Value string `json:"value"`
	}
	err := c.GetJSON(context.Background(), "ainselp_token", "/api/v1/invocations",
		url.Values{"agent": {"ops agent"}, "limit": {"1"}}, &out)
	if err != nil {
		t.Fatalf("GetJSON: %v", err)
	}

	if out.Value != "hi" {
		t.Errorf("decoded value = %q, want %q", out.Value, "hi")
	}
	if want := "Bearer ainselp_token"; rec.auth != want {
		t.Errorf("Authorization = %q, want %q", rec.auth, want)
	}
	if want := "/api/v1/invocations"; rec.path != want {
		t.Errorf("path = %q, want %q", rec.path, want)
	}
	if got := rec.query.Get("agent"); got != "ops agent" {
		t.Errorf("query agent = %q, want %q", got, "ops agent")
	}
	if got := rec.query.Get("limit"); got != "1" {
		t.Errorf("query limit = %q, want %q", got, "1")
	}
}

// TestGetJSONNoCredential checks the case a plugin hits when it is called without
// a user behind it: there is no credential to send, so no Authorization header
// goes out rather than a "Bearer " with nothing after it.
func TestGetJSONNoCredential(t *testing.T) {
	c, rec := hubStub(t, http.StatusOK, `{}`)

	if err := c.GetJSON(context.Background(), "", "/api/v1/invocations", nil, new(struct{})); err != nil {
		t.Fatalf("GetJSON: %v", err)
	}
	if rec.auth != "" {
		t.Errorf("Authorization = %q, want no header", rec.auth)
	}
}

// TestGetJSONWithoutOut checks that a caller who only wants to know whether the
// hub answers can pass no out at all and still get the status checked.
func TestGetJSONWithoutOut(t *testing.T) {
	c, _ := hubStub(t, http.StatusOK, `{"value":"hi"}`)

	if err := c.GetJSON(context.Background(), "ainselp_token", "/api/v1/invocations", nil, nil); err != nil {
		t.Fatalf("GetJSON: %v", err)
	}
}

// TestGetJSONStatusError checks that a hub which answers with a failure is
// reported as one, and as which one: a plugin has to tell "you may not see this"
// from "the hub is down", and the status code is the only thing that says.
func TestGetJSONStatusError(t *testing.T) {
	tests := []struct {
		name   string
		status int
	}{
		{name: "forbidden", status: http.StatusForbidden},
		{name: "not found", status: http.StatusNotFound},
		{name: "unauthorized", status: http.StatusUnauthorized},
		{name: "server error", status: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := hubStub(t, tt.status, `{"error":"no"}`)

			err := c.GetJSON(context.Background(), "ainselp_token", "/api/v1/invocations", nil, new(struct{}))
			if err == nil {
				t.Fatal("GetJSON returned no error for a non-2xx answer")
			}
			var se *StatusError
			if !errors.As(err, &se) {
				t.Fatalf("error = %v, want a *StatusError", err)
			}
			if se.Code != tt.status {
				t.Errorf("Code = %d, want %d", se.Code, tt.status)
			}
			// The credential is a token. It has no business being in a string
			// that a handler may well print or return.
			if strings.Contains(err.Error(), "ainselp_token") {
				t.Errorf("error %q leaks the credential", err)
			}
		})
	}
}

// TestGetJSONBadBody checks a hub that answers 200 with something that is not
// the JSON it promised: an error, and not a *StatusError, because the status
// said the request was fine.
func TestGetJSONBadBody(t *testing.T) {
	c, _ := hubStub(t, http.StatusOK, `<html>not json</html>`)

	err := c.GetJSON(context.Background(), "ainselp_token", "/api/v1/invocations", nil, new(struct{}))
	if err == nil {
		t.Fatal("GetJSON returned no error for a body that is not JSON")
	}
	var se *StatusError
	if errors.As(err, &se) {
		t.Errorf("error = %v, want something other than a *StatusError", err)
	}
}

// TestGetJSONUnreachable checks a hub that is not there at all — the hub scaled
// to zero, the Service name is wrong — as an error rather than a panic or a
// blocked caller.
func TestGetJSONUnreachable(t *testing.T) {
	c := NewClient("http://127.0.0.1:1")

	err := c.GetJSON(context.Background(), "ainselp_token", "/api/v1/invocations", nil, new(struct{}))
	if err == nil {
		t.Fatal("GetJSON returned no error against an unreachable hub")
	}
	var se *StatusError
	if errors.As(err, &se) {
		t.Errorf("error = %v, want a transport error", err)
	}
}

// TestGetJSONCancelled checks that the caller's context is honoured: a request
// the client gives up on stops the hub call instead of running on behind it.
func TestGetJSONCancelled(t *testing.T) {
	c, _ := hubStub(t, http.StatusOK, `{}`)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := c.GetJSON(ctx, "ainselp_token", "/api/v1/invocations", nil, new(struct{})); err == nil {
		t.Fatal("GetJSON returned no error against a cancelled context")
	}
}

// TestLastInvocation reads the hub's invocation list the way the console does:
// one agent, the newest row first, one row wanted.
func TestLastInvocation(t *testing.T) {
	c, rec := hubStub(t, http.StatusOK, `{"invocations":[
		{"id":"inv-2","agentName":"ops","status":"running","startTime":"2026-05-20T10:01:00Z"},
		{"id":"inv-1","agentName":"ops","status":"success","startTime":"2026-05-20T10:00:00Z"}
	],"total":2}`)

	got, err := c.LastInvocation(context.Background(), "ainselp_token", "ops")
	if err != nil {
		t.Fatalf("LastInvocation: %v", err)
	}
	if got == nil {
		t.Fatal("LastInvocation = nil, want the newest row")
	}
	// The list is newest first, so the first row is the last invocation.
	if want := (Invocation{ID: "inv-2", AgentName: "ops", Status: "running", StartTime: "2026-05-20T10:01:00Z"}); *got != want {
		t.Errorf("invocation = %+v, want %+v", *got, want)
	}
	if want := "/api/v1/invocations"; rec.path != want {
		t.Errorf("path = %q, want %q", rec.path, want)
	}
	if got := rec.query.Get("agent"); got != "ops" {
		t.Errorf("query agent = %q, want %q", got, "ops")
	}
	// One row is all a caller of LastInvocation reads, so one row is all the hub
	// is asked for.
	if got := rec.query.Get("limit"); got != "1" {
		t.Errorf("query limit = %q, want %q", got, "1")
	}
	if want := "Bearer ainselp_token"; rec.auth != want {
		t.Errorf("Authorization = %q, want %q", rec.auth, want)
	}
}

// TestLastInvocationEmpty checks the two shapes of "no invocations": the hub
// answers with an empty list, or with a body that carries no list at all. Both
// mean there is nothing to greet with, and not an error.
func TestLastInvocationEmpty(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "empty list", body: `{"invocations":[]}`},
		{name: "no key", body: `{}`},
		{name: "null list", body: `{"invocations":null}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := hubStub(t, http.StatusOK, tt.body)

			got, err := c.LastInvocation(context.Background(), "ainselp_token", "ops")
			if err != nil {
				t.Fatalf("LastInvocation: %v", err)
			}
			if got != nil {
				t.Errorf("invocation = %+v, want nil", *got)
			}
		})
	}
}

// TestLastInvocationStatusError checks that the status the hub answers with
// survives the trip, because what the caller does with a 404 for an agent it may not
// read (say nothing) and with a 500 (say the hub is down) is not the same.
func TestLastInvocationStatusError(t *testing.T) {
	c, _ := hubStub(t, http.StatusNotFound, `{"error":"not found"}`)

	got, err := c.LastInvocation(context.Background(), "ainselp_token", "ops")
	if got != nil {
		t.Errorf("invocation = %+v, want nil on error", *got)
	}
	var se *StatusError
	if !errors.As(err, &se) {
		t.Fatalf("error = %v, want a *StatusError", err)
	}
	if se.Code != http.StatusNotFound {
		t.Errorf("Code = %d, want %d", se.Code, http.StatusNotFound)
	}
}

// TestStatusErrorMessage checks the text a caller sees when it does not dig the
// code out of the error: it names the status the hub answered with, and nothing
// else — in particular not the credential.
func TestStatusErrorMessage(t *testing.T) {
	err := error(&StatusError{Code: http.StatusForbidden})
	if msg := err.Error(); !strings.Contains(msg, "403") {
		t.Errorf("Error() = %q, want it to name status 403", msg)
	}
	if msg := err.Error(); strings.Contains(msg, "ainselp") || strings.Contains(msg, "Bearer") {
		t.Errorf("Error() = %q, want no credential in it", msg)
	}
}
