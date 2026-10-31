// Package settings keeps the configuration the admin owns: one value per
// (role, field), each carrying the dirty flag that says whether an admin put it
// there. It is the read and write path behind GET/PUT /api/settings; nothing
// here talks to the hub — applying a value to the agents a plugin created is
// the reconcile pass, not this package (docs/managed-agents.md).
//
// A field with no row is a field nobody has edited: its value is the shipped
// default, and it stays the shipped default through every upgrade until an
// admin edits it. The dirty flag is what tells the two apart — the winner
// rule: an upgrade auto-adopts the new default for every field nobody touched
// (AdoptDefaults) and keeps what an admin edited. defaultVersion records which
// shipped default a row was edited away from (or last re-adopted), so a later
// upgrade can say "new version available" against the right text.
//
// This store is in memory: it shows the shape, and a restart forgets every
// edit. A plugin that manages agents keeps the same rows in its own store —
// the reference keeps them in a SQLite `settings` table (role, field, value,
// dirty, default_version; PK (role, field)) in the same file as its install
// records. Like every settings store, this one holds no secret: an MCP token
// field stores the name of the env var a token arrives in, never a token.
package settings

import (
	"strings"
	"sync"
)

// Roles and Fields are the plugin's vocabulary, not the platform's: a plugin
// replaces them with the roles it installs and the fields it owns. The names
// are the API's, so the console renders whatever the plugin ships without
// knowing which of them exist.
var (
	Roles  = []string{"refiner", "developer", "reviewer"}
	Fields = []string{FieldPersonaText, FieldSkillText}
)

// The settings fields. The texts are the two the managed pattern exists for;
// a plugin adds its wiring fields (LLM provider/model, MCP URL, token env)
// here as it grows.
const (
	FieldPersonaText = "personaText"
	FieldSkillText   = "skillText"
)

// Default returns the shipped default of one field of one role: what a field
// holds until an admin says otherwise, and what an upgrade re-adopts for every
// field nobody edited. A real plugin reads the texts from embedded content (a
// persona file per role, the skill's shipped body); consts keep the skeleton
// small. An unknown role or field answers "".
func Default(role, field string) string {
	switch field {
	case FieldPersonaText:
		return "You are the " + role + " agent, created and configured by this plugin."
	case FieldSkillText:
		return "This skill documents the " + role + " role."
	}
	return ""
}

// Setting is one (role, field) as the API answers it: the effective value,
// whether an admin put it there, and the shipped default behind it with the
// version that produced that default.
type Setting struct {
	Role           string `json:"role"`
	Field          string `json:"field"`
	Value          string `json:"value"`
	Dirty          bool   `json:"dirty"`
	Default        string `json:"default"`
	DefaultVersion string `json:"defaultVersion"`
}

// Edit is one field an admin asked to change: a new value (which marks the
// field dirty) or a reset (which clears the flag and re-adopts the default).
type Edit struct {
	Role  string `json:"role"`
	Field string `json:"field"`
	Value string `json:"value"`
	Reset bool   `json:"reset"`
}

// FieldError names one refused edit, so a form can mark the field that caused
// it instead of guessing from a sentence.
type FieldError struct {
	Role   string `json:"role"`
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

// ValidationError is the answer to a refused PUT: every bad field, named, and
// nothing written. A batch is all or nothing precisely so a half-applied edit
// never reads as a saved one.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		parts = append(parts, f.Role+"."+f.Field+": "+f.Reason)
	}
	return "invalid settings: " + strings.Join(parts, "; ")
}

// row is one persisted (role, field): the admin's value, whether an admin put
// it there, and the version of the shipped default it was last measured
// against.
type row struct {
	value          string
	dirty          bool
	defaultVersion string
}

// Store holds the rows. It is safe for concurrent requests.
type Store struct {
	mu   sync.Mutex
	rows map[string]row

	// version is the plugin's own version — the manifest's, taken from the
	// parsed manifest at startup, so a default can be tagged with the version
	// that shipped it without a second source to drift.
	version string
}

// New returns an empty store: every field at its shipped default, which is
// also exactly what a fresh install and a reset one look like.
func New(version string) *Store {
	return &Store{rows: map[string]row{}, version: version}
}

func key(role, field string) string { return role + "\x00" + field }

// All returns every (role, field) in a stable order (Roles × Fields), the
// edited rows folded over the shipped defaults. Never empty, so the console
// renders the page without knowing which fields exist.
func (s *Store) All() []Setting {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]Setting, 0, len(Roles)*len(Fields))
	for _, role := range Roles {
		for _, field := range Fields {
			r, edited := s.rows[key(role, field)]
			value := Default(role, field)
			defaultVersion := s.version
			if edited {
				value = r.value
				defaultVersion = r.defaultVersion
			}
			out = append(out, Setting{
				Role: role, Field: field, Value: value,
				Dirty: r.dirty, Default: Default(role, field),
				DefaultVersion: defaultVersion,
			})
		}
	}
	return out
}

// Effective returns the value a field should have right now — the admin's edit
// while the row is dirty, the shipped default otherwise. This is what a
// reconcile pass writes, and what the skill endpoint serves (the hub re-fetches
// skill bodies every sync pass, so an edit lands without any push).
func (s *Store) Effective(role, field string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rows[key(role, field)]; ok {
		return r.value
	}
	return Default(role, field)
}

// Save applies a batch of edits, all or nothing: any unknown role or field
// refuses the whole batch with a ValidationError naming each bad edit, and
// nothing is written. An edit marks its field dirty and records the current
// version as the default it was made against; a reset re-adopts the shipped
// default and clears the flag, keeping the row so an upgrade can still tell a
// reset field from one nobody ever touched.
func (s *Store) Save(edits []Edit) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var bad []FieldError
	for _, e := range edits {
		switch {
		case indexOf(Roles, e.Role) < 0:
			bad = append(bad, FieldError{Role: e.Role, Field: e.Field, Reason: "unknown role"})
		case indexOf(Fields, e.Field) < 0:
			bad = append(bad, FieldError{Role: e.Role, Field: e.Field, Reason: "unknown field"})
		}
	}
	if len(bad) > 0 {
		return &ValidationError{Fields: bad}
	}

	for _, e := range edits {
		k := key(e.Role, e.Field)
		if e.Reset {
			s.rows[k] = row{value: Default(e.Role, e.Field), defaultVersion: s.version}
			continue
		}
		s.rows[k] = row{value: e.Value, dirty: true, defaultVersion: s.version}
	}
	return nil
}

// AdoptDefaults is the upgrade half of the winner rule, run at startup after a
// version change: every field nobody edited whose row still measures against an
// older default moves to the shipped default of the running version. Edited
// fields are kept untouched — value and default_version both — so the console
// can still offer "new version available — apply?" as a diff against the
// default the edit was made against. It returns how many rows moved; a
// reconcile pass writes the moved ones out.
func (s *Store) AdoptDefaults() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	moved := 0
	for k, r := range s.rows {
		if r.dirty || r.defaultVersion == s.version {
			continue
		}
		role, field, ok := splitKey(k)
		if !ok {
			continue
		}
		s.rows[k] = row{value: Default(role, field), defaultVersion: s.version}
		moved++
	}
	return moved
}

func splitKey(k string) (role, field string, ok bool) {
	parts := strings.SplitN(k, "\x00", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func indexOf(list []string, v string) int {
	for i, s := range list {
		if s == v {
			return i
		}
	}
	return -1
}
