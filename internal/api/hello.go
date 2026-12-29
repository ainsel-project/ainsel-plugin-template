// Package api holds the plugin's backend HTTP handlers — the routes declared
// by `api.basePath` in the manifest. The console reaches them only through the
// AInsel hub proxy (which mounts them under /api/v1/plugins/<id>/api), but they are
// plain handlers with no hub-specific assumptions, so they run unchanged when the
// plugin is started on its own. What they do assume is the caller: a request the hub
// minted no credential for is answered with 401 rather than with the plugin's own
// identity, which is the one thing a question about the caller must never get.
package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/ainsel-project/ainsel-plugin-template/internal/hub"
)

// HelloResponse is the body of GET /api/hello.
type HelloResponse struct {
	Message string `json:"message"`
	Version string `json:"version"`

	// Caller is who the hub said was asking. It is absent when nobody did: a
	// plugin run on its own has no caller to report.
	Caller *HelloCaller `json:"caller,omitempty"`

	// LastInvocation is the most recent run of the agent that was greeted. It is
	// absent when there was no agent to look up, no hub to ask, or nothing the caller
	// is allowed to see.
	LastInvocation *hub.Invocation `json:"lastInvocation,omitempty"`
}

// HelloCaller is the part of the verified caller the reply carries: a name to
// greet and the groups to greet them in. The subject, the permissions and the admin
// flag stay out — the console asked for a greeting, and the hub already tells a
// caller who they are, at GET /api/v1/plugin-context.
type HelloCaller struct {
	Username string      `json:"username"`
	Groups   []hub.Group `json:"groups"`
}

// errorResponse is the body of a reply that reports a failure instead of a
// greeting.
type errorResponse struct {
	Error string `json:"error"`
}

// Hello returns the handler for GET /api/hello: it greets the agent identified by
// the `agent` query parameter — an agent id (`metadata.name`), which is what the
// hub matches agents by and what the `agent.panel` slot hands the plugin — and
// failing that the caller the hub forwarded, and failing both reports where the
// greeting came from. version is the plugin's own version, so the console can show
// which build answered. client is the hub to ask about that agent; nil means there
// is no hub to ask, and the greeting is all there is.
//
// A request has to carry the credential the hub minted for the caller. One that does
// not — a curl against a plugin run on its own, or a caller who slipped past the
// proxy — is a 401: there is nobody to greet, and the plugin does not greet as itself.
//
// The handler accepts any method; the route pattern it is mounted on
// ("GET /api/hello" in internal/server) is what answers other methods with 405.
func Hello(version string, client *hub.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		credential := hub.CredentialFromRequest(r)
		if credential == "" {
			missingCredential(w)
			return
		}

		caller, hasCaller := hub.CallerFromRequest(r)
		agent := r.URL.Query().Get("agent")

		// The agent the caller named comes first, because the caller asked about
		// it. Without one the caller is greeted by name — and a caller with no
		// name to greet is no one to greet, so the plugin greets itself.
		message := "Hello from hello-world!"
		switch {
		case agent != "":
			message = "Hello, " + agent + "!"
		case hasCaller && caller.Username != "":
			message = "Hello, " + caller.Username + "!"
		}

		res := HelloResponse{Message: message, Version: version}
		if hasCaller {
			groups := caller.Groups
			if groups == nil {
				// A console that renders a caller's groups should not have to
				// cope with null and an empty list being the same answer.
				groups = []hub.Group{}
			}
			res.Caller = &HelloCaller{Username: caller.Username, Groups: groups}
		}

		// The lookup happens when both of its parts are there: an agent to look up
		// and a hub to ask. The credential to ask with is already guaranteed — a
		// request without it never reached this line. Without the other two there is
		// nothing to report, and that is a plain greeting rather than a failure.
		if agent != "" && client != nil {
			invocation, err := client.LastInvocation(r.Context(), credential, agent)
			switch {
			case err == nil:
				res.LastInvocation = invocation
			case hubMayNotSee(err):
				// The hub answered properly and the answer is "not yours" or
				// "not there": the invocation is left out and the greeting
				// stands, because the caller asked for a greeting and got one.
			default:
				// Anything else is a hub the plugin cannot get a reply out of,
				// and the console should hear that rather than get a greeting
				// that quietly left something out.
				hubUnavailable(w, err)
				return
			}
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(res); err != nil {
			// The status line is already written, so there is nothing left to
			// report to the client; a broken pipe is the usual cause.
			return
		}
	}
}

// missingCredential answers for a request the hub minted no credential for. There is
// no caller behind it, so there is nobody to greet and nothing to answer a question
// about the caller with — and the plugin's own identity is the answer that would read
// like a caller was there. The same body and status the platform's guide asks for.
func missingCredential(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	// The status line is written, so an encode failure here has the client gone as
	// its usual cause.
	_ = json.NewEncoder(w).Encode(errorResponse{Error: "missing credential"})
}

// hubMayNotSee reports whether an error from the hub means the caller simply
// cannot see this rather than the hub failing to answer. 404 is the hub's opaque
// answer for an agent the caller may not read and for one that is not there (it does
// not say which); 403 is a gate on the caller itself, such as a permission the plugin
// was not approved for. All of them are the hub working, and none is a reason to fail
// the request.
func hubMayNotSee(err error) bool {
	var status *hub.StatusError
	if !errors.As(err, &status) {
		return false
	}
	return status.Code == http.StatusForbidden || status.Code == http.StatusNotFound
}

// hubUnavailable answers for a hub the plugin got no usable answer out of: the
// greeting is not served, because a reply that silently drops what it could not
// fetch reads like a plugin that worked.
func hubUnavailable(w http.ResponseWriter, err error) {
	// The status the hub answered with, when it answered at all. Not the request:
	// it carries the credential, which has no business reaching a log.
	var status *hub.StatusError
	if errors.As(err, &status) {
		log.Printf("api: hub returned %d", status.Code)
	} else {
		log.Printf("api: hub did not answer")
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	// The status line is written, so an encode failure here has the client gone as
	// its usual cause.
	_ = json.NewEncoder(w).Encode(errorResponse{Error: "hub unavailable"})
}
