package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ainsel-project/ainsel-plugin-template/internal/settings"
)

// settingsRequest builds a request the hub would have minted: the credential
// every API route requires, and a context saying whether the caller is the
// admin these routes belong to.
func settingsRequest(method, body string, credential, admin bool) *http.Request {
	req := httptest.NewRequest(method, "/api/settings", strings.NewReader(body))
	if credential {
		req.Header.Set("X-Ainsel-Credential", "ainselp_scoped")
	}
	if admin {
		ctx := base64.RawURLEncoding.EncodeToString([]byte(`{"username":"admin","isAdmin":true}`))
		req.Header.Set("X-Ainsel-Context", ctx)
	}
	return req
}

// decodeSettings reads a settingsResponse body.
func decodeSettings(t *testing.T, body []byte) settingsResponse {
	t.Helper()
	var res settingsResponse
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatalf("decoding response: %v (body %q)", err, body)
	}
	return res
}

// findSetting picks one (role, field) out of a response.
func findSetting(t *testing.T, res settingsResponse, role, field string) settings.Setting {
	t.Helper()
	for _, s := range res.Settings {
		if s.Role == role && s.Field == field {
			return s
		}
	}
	t.Fatalf("response has no %s.%s: %+v", role, field, res.Settings)
	return settings.Setting{}
}

// TestSettingsGet walks the settings routes the way the console reaches them:
// every (role, field) listed with its default behind it, and the refusals that
// guard an admin's own data — no credential, no caller; no admin, nothing.
func TestSettingsGet(t *testing.T) {
	store := settings.New("0.1.0")
	h := Settings(store)

	t.Run("lists every field with its default", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, settingsRequest(http.MethodGet, "", true, true))

		if rec.Result().StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Result().StatusCode, rec.Body.String())
		}
		res := decodeSettings(t, rec.Body.Bytes())
		if want := len(settings.Roles) * len(settings.Fields); len(res.Settings) != want {
			t.Fatalf("listed %d settings, want %d", len(res.Settings), want)
		}
		got := findSetting(t, res, "developer", settings.FieldPersonaText)
		if got.Value != settings.Default("developer", settings.FieldPersonaText) {
			t.Errorf("value = %q, want the shipped default", got.Value)
		}
		if got.Dirty {
			t.Error("fresh store reports an edited field")
		}
	})

	tests := []struct {
		name       string
		credential bool
		admin      bool
		wantStatus int
		wantError  string
	}{
		{
			// The same 401 rule every API route follows: a request the hub minted
			// no credential for has no caller whose settings these are.
			name:       "no credential is a 401",
			wantStatus: http.StatusUnauthorized,
			wantError:  "missing credential",
		},
		{
			// A caller is not an admin: the settings shape every agent the plugin
			// created, so a non-admin reads nothing.
			name:       "non-admin is a 403",
			credential: true,
			wantStatus: http.StatusForbidden,
			wantError:  "admin required",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, settingsRequest(http.MethodGet, "", tt.credential, tt.admin))

			if rec.Result().StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %q)", rec.Result().StatusCode, tt.wantStatus, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tt.wantError) {
				t.Errorf("body = %q, want it to say %q", rec.Body.String(), tt.wantError)
			}
		})
	}
}

// TestSettingsPut covers the write path: an edit comes back dirty, a reset
// comes back at the default, and a bad name comes back named with nothing
// written.
func TestSettingsPut(t *testing.T) {
	store := settings.New("0.1.0")
	h := Settings(store)

	t.Run("edit marks dirty", func(t *testing.T) {
		body := `{"settings":[{"role":"developer","field":"personaText","value":"mine"}]}`
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, settingsRequest(http.MethodPut, body, true, true))

		if rec.Result().StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Result().StatusCode, rec.Body.String())
		}
		got := findSetting(t, decodeSettings(t, rec.Body.Bytes()), "developer", settings.FieldPersonaText)
		if got.Value != "mine" || !got.Dirty {
			t.Errorf("after edit: value=%q dirty=%v, want %q and dirty", got.Value, got.Dirty, "mine")
		}
		if got.Default != settings.Default("developer", settings.FieldPersonaText) {
			t.Errorf("default = %q, want the shipped default still reported", got.Default)
		}
	})

	t.Run("reset re-adopts the default", func(t *testing.T) {
		body := `{"settings":[{"role":"developer","field":"personaText","reset":true}]}`
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, settingsRequest(http.MethodPut, body, true, true))

		if rec.Result().StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Result().StatusCode, rec.Body.String())
		}
		got := findSetting(t, decodeSettings(t, rec.Body.Bytes()), "developer", settings.FieldPersonaText)
		if got.Value != settings.Default("developer", settings.FieldPersonaText) || got.Dirty {
			t.Errorf("after reset: value=%q dirty=%v, want the default and clean", got.Value, got.Dirty)
		}
	})

	t.Run("unknown field is refused with nothing written", func(t *testing.T) {
		before := store.Effective("refiner", settings.FieldSkillText)
		body := `{"settings":[{"role":"refiner","field":"personaText","value":"ok"},{"role":"refiner","field":"secretToken","value":"nope"}]}`
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, settingsRequest(http.MethodPut, body, true, true))

		if rec.Result().StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400 (body %q)", rec.Result().StatusCode, rec.Body.String())
		}
		var res struct {
			Error  string                `json:"error"`
			Fields []settings.FieldError `json:"fields"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("decoding refusal: %v (body %q)", err, rec.Body.String())
		}
		if len(res.Fields) != 1 || res.Fields[0].Field != "secretToken" {
			t.Errorf("refusal names %+v, want exactly the bad field", res.Fields)
		}
		// The batch is all or nothing: the valid edit of a refused batch did not land.
		if got := store.Effective("refiner", settings.FieldSkillText); got != before {
			t.Errorf("refused batch wrote something: %q", got)
		}
		// And the personaText edit in the same batch is gone too.
		if got := store.Effective("refiner", settings.FieldPersonaText); got != settings.Default("refiner", settings.FieldPersonaText) {
			t.Errorf("refused batch wrote the valid edit: %q", got)
		}
	})

	t.Run("empty batch is a 400", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, settingsRequest(http.MethodPut, `{"settings":[]}`, true, true))
		if rec.Result().StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Result().StatusCode)
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, settingsRequest(http.MethodPost, "", true, true))
		if rec.Result().StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Result().StatusCode)
		}
	})
}
