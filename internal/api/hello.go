// Package api holds the plugin's backend HTTP handlers — the routes declared
// by `api.basePath` in the manifest. The console reaches them only through the
// AInsel hub proxy (which mounts them under /plugins/<id>), but they are plain
// handlers with no hub-specific assumptions, so they run unchanged when the
// plugin is started on its own.
package api

import (
	"encoding/json"
	"net/http"
)

// HelloResponse is the body of GET /api/hello.
type HelloResponse struct {
	Message string `json:"message"`
	Version string `json:"version"`
}

// Hello returns the handler for GET /api/hello: it greets the agent named by
// the `agent` query parameter, or reports where the greeting came from when no
// agent is named. version is the plugin's own version, so the console can show
// which build answered.
//
// The handler accepts any method; the route pattern it is mounted on
// ("GET /api/hello" in internal/server) is what answers other methods with 405.
func Hello(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		message := "Hello from hello-world!"
		if agent := r.URL.Query().Get("agent"); agent != "" {
			message = "Hello, " + agent + "!"
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(HelloResponse{
			Message: message,
			Version: version,
		}); err != nil {
			// The status line is already written, so there is nothing left to
			// report to the client; a broken pipe is the usual cause.
			return
		}
	}
}
