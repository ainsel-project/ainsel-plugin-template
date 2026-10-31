package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/ainsel-project/ainsel-plugin-template/internal/hub"
	"github.com/ainsel-project/ainsel-plugin-template/internal/settings"
)

// settingsSource is what the settings routes need of the store: read every
// field with its default folded in, and apply a batch whole or not at all. The
// *settings.Store satisfies it; a plugin that persists its rows keeps the same
// two methods.
type settingsSource interface {
	All() []settings.Setting
	Save(edits []settings.Edit) error
}

// settingsResponse is both what GET and what a successful PUT answer: the full
// set, edited rows included. Never null — the set is always every
// (role, field), so the console renders the page without knowing which fields
// exist.
type settingsResponse struct {
	Settings []settings.Setting `json:"settings"`
}

// Settings serves the role settings routes — GET /api/settings and PUT
// /api/settings — the read and write face of the managed-agents pattern
// (docs/managed-agents.md): the values here apply to every install the plugin
// has, per role, with no per-install overrides.
//
// Both routes are the admin's. They are behind the hub like every API route —
// a request with no credential is the same 401 as GET /api/hello's, because
// there is no caller whose edits these could be — and beyond it a caller the
// hub did not describe as an admin gets a 403: these values shape every agent
// the plugin created, so they are nobody else's to read, let alone set. A
// plugin run on its own has no hub and no caller, so it serves the routes and
// answers them all 403; the store is still reachable in-process.
//
// No reconcile happens here. A real plugin triggers a pass over exactly the
// resources a saved field owns after a successful PUT (a failing pass is
// logged, not the admin's problem — the save is the contract), and a startup
// pass after an upgrade calls settings.AdoptDefaults first. See
// docs/managed-agents.md.
func Settings(store settingsSource) http.Handler {
	mux := http.NewServeMux()

	// GET /api/settings — every (role, field) with its effective value, its
	// dirty flag, and the shipped default with the version that produced it.
	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		if !adminOnly(w, r) {
			return
		}
		writeJSON(w, http.StatusOK, settingsResponse{Settings: store.All()})
	})

	// PUT /api/settings — update one or more fields, each either an edit
	// (marks the field dirty) or a reset (clears the flag and re-adopts the
	// default). A refused edit answers with a field-level error for each bad
	// one and writes nothing; on success the answer is the full set, so the
	// console sees the new dirty flags without a second read.
	mux.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		if !adminOnly(w, r) {
			return
		}

		var req struct {
			Settings []struct {
				Role  string `json:"role"`
				Field string `json:"field"`
				Value string `json:"value"`
				Reset bool   `json:"reset"`
			} `json:"settings"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			badRequest(w, "invalid json")
			return
		}
		if len(req.Settings) == 0 {
			badRequest(w, "no settings to update")
			return
		}

		edits := make([]settings.Edit, 0, len(req.Settings))
		for _, e := range req.Settings {
			edits = append(edits, settings.Edit{
				Role: e.Role, Field: e.Field, Value: e.Value, Reset: e.Reset,
			})
		}

		if err := store.Save(edits); err != nil {
			// A refused edit is the caller's answer, not a failure to hide:
			// every bad field, named, so the form can mark it.
			var invalid *settings.ValidationError
			if errors.As(err, &invalid) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(struct {
					Error  string                `json:"error"`
					Fields []settings.FieldError `json:"fields"`
				}{Error: "invalid settings", Fields: invalid.Fields})
				return
			}
			log.Printf("api: settings: store.Save: %v", err)
			serverError(w)
			return
		}

		writeJSON(w, http.StatusOK, settingsResponse{Settings: store.All()})
	})

	return mux
}

// adminOnly guards the settings routes: the credential rule first (no
// credential, no answer — the same 401 every route about the caller gives),
// then the caller the hub described. An absent or non-admin caller is a 403:
// the settings apply to every install, so they are the admin's alone — and a
// caller read from no context header is no admin, because the plugin does not
// grant itself the identity the hub did not forward.
func adminOnly(w http.ResponseWriter, r *http.Request) bool {
	if hub.CredentialFromRequest(r) == "" {
		missingCredential(w)
		return false
	}
	caller, ok := hub.CallerFromRequest(r)
	if !ok || !caller.IsAdmin {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(errorResponse{Error: "admin required"})
		return false
	}
	return true
}

// writeJSON answers with body as JSON; an encode failure has the client gone
// as its usual cause, and the status line is already written.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// badRequest answers a request the route cannot use at all — a body that is
// not JSON, or one that asks to update nothing.
func badRequest(w http.ResponseWriter, reason string) {
	writeJSON(w, http.StatusBadRequest, errorResponse{Error: reason})
}

// serverError answers a failure of the plugin's own with the one thing the
// console can act on: nothing here, retried later. The detail is in the log.
func serverError(w http.ResponseWriter) {
	writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "settings unavailable"})
}
