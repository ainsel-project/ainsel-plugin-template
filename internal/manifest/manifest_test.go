package manifest

import (
	"strings"
	"testing"

	plugintemplate "github.com/ainsel-project/ainsel-plugin-template"
)

// TestShippedManifestIsValid checks the manifest the template ships with
// against the platform rules: it must parse, identify itself as the
// hello-world plugin, target a plugin API the host accepts, and fill a
// known slot.
func TestShippedManifestIsValid(t *testing.T) {
	m, err := Parse(plugintemplate.ManifestJSON)
	if err != nil {
		t.Fatalf("Parse(shipped manifest) = error, want none: %v", err)
	}
	if m.ID != "hello-world" {
		t.Errorf("manifest ID = %q, want %q", m.ID, "hello-world")
	}
	ok, err := Compatible(m.PluginAPI, HostAPIVersion)
	if err != nil {
		t.Fatalf("Compatible(%q, %q) = error, want none: %v", m.PluginAPI, HostAPIVersion, err)
	}
	if !ok {
		t.Errorf("Compatible(%q, %q) = false, want true", m.PluginAPI, HostAPIVersion)
	}
	if m.UI == nil {
		t.Fatal("manifest has no ui spec, want slots to be set")
	}
	if got := m.UI.Slots["agent.panel"]; got != "HelloAgentPanel" {
		t.Errorf(`ui.slots["agent.panel"] = %q, want "HelloAgentPanel"`, got)
	}
}

// TestRejectsUnknownField checks that the shipped manifest is still parsed
// strictly: a key the schema does not know about must be rejected, not
// silently dropped.
func TestRejectsUnknownField(t *testing.T) {
	// Take the shipped manifest and append an "extra" member before the
	// closing brace.
	body := strings.TrimSpace(string(plugintemplate.ManifestJSON))
	if !strings.HasSuffix(body, "}") {
		t.Fatalf("shipped manifest does not end with '}': %q", body)
	}
	data := strings.TrimSuffix(body, "}") + `,"extra":1}`

	_, err := Parse([]byte(data))
	if err == nil {
		t.Fatal("Parse(manifest with unknown field) = nil error, want rejection")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Errorf("Parse error = %v, want it to contain %q", err, "unknown field")
	}
}
