package settings

import (
	"errors"
	"testing"
)

// TestDefaultUntilEdited is the created-only starting state: a fresh store
// answers every field with its shipped default and marks nothing dirty — the
// same answer a fresh install and a reset one give.
func TestDefaultUntilEdited(t *testing.T) {
	s := New("0.1.0")

	if got, want := s.Effective("developer", FieldPersonaText), Default("developer", FieldPersonaText); got != want {
		t.Errorf("Effective = %q, want the shipped default %q", got, want)
	}
	all := s.All()
	if want := len(Roles) * len(Fields); len(all) != want {
		t.Fatalf("All returned %d settings, want %d (every role × field)", len(all), want)
	}
	for _, set := range all {
		if set.Dirty {
			t.Errorf("%s.%s is dirty on a fresh store", set.Role, set.Field)
		}
		if set.Value != set.Default {
			t.Errorf("%s.%s value = %q, want the default %q", set.Role, set.Field, set.Value, set.Default)
		}
		if set.DefaultVersion != "0.1.0" {
			t.Errorf("%s.%s defaultVersion = %q, want the running version", set.Role, set.Field, set.DefaultVersion)
		}
	}
}

// TestSaveMarksDirty is the dirty flag's whole point: the first admin edit is
// what makes a field's value an admin's rather than the plugin's, and the
// answer to a PUT is the full set, so the console sees the new flags without a
// second read.
func TestSaveMarksDirty(t *testing.T) {
	s := New("0.1.0")

	if err := s.Save([]Edit{{Role: "developer", Field: FieldPersonaText, Value: "mine"}}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, want := s.Effective("developer", FieldPersonaText), "mine"; got != want {
		t.Errorf("Effective = %q, want %q", got, want)
	}
	// The other roles and fields are untouched: settings are per (role, field).
	if got, want := s.Effective("refiner", FieldPersonaText), Default("refiner", FieldPersonaText); got != want {
		t.Errorf("untouched field changed: %q, want %q", got, want)
	}

	all := s.All()
	var edited *Setting
	for i, set := range all {
		if set.Role == "developer" && set.Field == FieldPersonaText {
			edited = &all[i]
		}
	}
	if edited == nil {
		t.Fatal("All does not list developer.personaText")
	}
	if !edited.Dirty {
		t.Error("edited field is not dirty")
	}
	if edited.Default != Default("developer", FieldPersonaText) {
		t.Errorf("default = %q, want the shipped default to still be reported", edited.Default)
	}
}

// TestSaveRefusesWholeBatch is the "never a partial silent write" rule: one bad
// name refuses every edit in the batch, and each bad one comes back named.
func TestSaveRefusesWholeBatch(t *testing.T) {
	s := New("0.1.0")

	err := s.Save([]Edit{
		{Role: "developer", Field: FieldPersonaText, Value: "should not land"},
		{Role: "wizard", Field: FieldPersonaText, Value: "no such role"},
		{Role: "refiner", Field: "secretToken", Value: "no such field"},
	})
	var invalid *ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("Save = %v, want a *ValidationError", err)
	}
	if len(invalid.Fields) != 2 {
		t.Fatalf("ValidationError names %d fields, want 2: %v", len(invalid.Fields), invalid.Fields)
	}
	if got := s.Effective("developer", FieldPersonaText); got != Default("developer", FieldPersonaText) {
		t.Errorf("the valid edit of a refused batch was applied: %q", got)
	}
}

// TestResetReAdoptsDefault: resetting clears the dirty flag and moves the value
// back to the shipped default — but keeps the row, so the field still reads as
// one an admin has been to.
func TestResetReAdoptsDefault(t *testing.T) {
	s := New("0.1.0")
	if err := s.Save([]Edit{{Role: "reviewer", Field: FieldSkillText, Value: "edited"}}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := s.Save([]Edit{{Role: "reviewer", Field: FieldSkillText, Reset: true}}); err != nil {
		t.Fatalf("Save (reset): %v", err)
	}

	if got, want := s.Effective("reviewer", FieldSkillText), Default("reviewer", FieldSkillText); got != want {
		t.Errorf("Effective = %q, want the default %q", got, want)
	}
	for _, set := range s.All() {
		if set.Role == "reviewer" && set.Field == FieldSkillText && set.Dirty {
			t.Error("reset field is still dirty")
		}
	}
}

// TestAdoptDefaults is the winner rule across an upgrade. The store here stands
// at 0.2.0 with rows written while the plugin shipped 0.1.0: the field nobody
// edited moves to the new default, the edited one keeps both its value and the
// old default_version it was edited away from, so the console can still diff
// the edit against the default it replaced.
func TestAdoptDefaults(t *testing.T) {
	s := New("0.2.0")
	s.rows[key("developer", FieldPersonaText)] = row{value: "admin's text", dirty: true, defaultVersion: "0.1.0"}
	s.rows[key("refiner", FieldSkillText)] = row{value: "old shipped text", defaultVersion: "0.1.0"}

	if moved := s.AdoptDefaults(); moved != 1 {
		t.Errorf("AdoptDefaults moved %d rows, want 1 (only the un-edited one)", moved)
	}

	if got, want := s.Effective("refiner", FieldSkillText), Default("refiner", FieldSkillText); got != want {
		t.Errorf("un-edited field = %q, want the new default %q", got, want)
	}
	edited := s.rows[key("developer", FieldPersonaText)]
	if edited.value != "admin's text" || edited.defaultVersion != "0.1.0" {
		t.Errorf("edited field was overwritten: %+v", edited)
	}

	// A second pass moves nothing: adoption is idempotent, so a pod restart
	// after the upgrade is free.
	if moved := s.AdoptDefaults(); moved != 0 {
		t.Errorf("second AdoptDefaults moved %d rows, want 0", moved)
	}
}
