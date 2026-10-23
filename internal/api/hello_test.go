package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestHello checks the greeting the plugin's one API route returns: the agent
// name is used when the caller passes one, and the method restriction comes
// from the route pattern the handler is mounted on — ServeMux answers a POST
// to a "GET …" pattern with 405, so the handler itself stays method-free.
func TestHello(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/hello", Hello("0.1.0"))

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
