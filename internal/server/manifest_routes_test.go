package server

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	plugintemplate "github.com/ainsel-project/ainsel-plugin-template"
	pluginapi "github.com/ainsel-project/ainsel/shared/api/plugin"
)

// routes builds a manifest that declares the paths New mounts, with one field
// left for a test to break.
func routes(apiBase, mcpPath, uiEntry string) *pluginapi.Manifest {
	m := &pluginapi.Manifest{ID: "hello-world", DisplayName: "Hello World", Version: "0.1.0", PluginAPI: "1.1"}
	if apiBase != "" {
		m.API = &pluginapi.APISpec{BasePath: apiBase}
	}
	if mcpPath != "" {
		m.MCP = &pluginapi.MCPSpec{Path: mcpPath}
	}
	if uiEntry != "" {
		m.UI = &pluginapi.UISpec{Entry: uiEntry}
	}
	return m
}

// routesWithSkills is routes with skill declarations added, so a skills case
// breaks one path and nothing else.
func routesWithSkills(skills ...pluginapi.SkillSpec) *pluginapi.Manifest {
	m := routes("/api", "/mcp", "/ui/index.js")
	m.Skills = skills
	return m
}

// declaredSkill is one skills[] entry with its description filled in: the check
// under test only ever reads the path.
func declaredSkill(name, path string) pluginapi.SkillSpec {
	return pluginapi.SkillSpec{Name: name, Description: "How to use it", Path: path}
}

// testSkills is the skill tree New would serve: the document the shipped
// manifest declares, plus one more, so a declared path can be checked against a
// document that is there and one that is not. TestServerRoutes walks the same
// tree through the real mux.
func testSkills() fs.FS {
	return fstest.MapFS{
		"hello/SKILL.md": &fstest.MapFile{Data: []byte("# hello\n")},
		"guide/SKILL.md": &fstest.MapFile{Data: []byte("# guide\n")},
	}
}

// TestShippedManifestDeclaresAudienceAndSkill pins what the shipped manifest
// declares about its tool and its skill: the hub routes `hello` by its audience,
// and every skill it registers has to be a document this binary actually serves
// at the declared path.
func TestShippedManifestDeclaresAudienceAndSkill(t *testing.T) {
	m, err := pluginapi.Parse(plugintemplate.ManifestJSON)
	if err != nil {
		t.Fatalf("parse embedded manifest: %v", err)
	}

	// An agent and an operator may both call the template's one tool, which is
	// also what a manifest that names no audience means.
	if got := m.ToolAudience("hello"); got != pluginapi.AudienceBoth {
		t.Errorf(`ToolAudience("hello") = %q, want %q`, got, pluginapi.AudienceBoth)
	}

	if len(m.Skills) != 1 {
		t.Fatalf("manifest declares %d skills, want exactly one: %+v", len(m.Skills), m.Skills)
	}
	sk := m.Skills[0]
	if sk.Name != "hello" {
		t.Errorf("skills[0].name = %q, want %q", sk.Name, "hello")
	}
	if sk.Path != "/skills/hello/SKILL.md" {
		t.Errorf("skills[0].path = %q, want %q", sk.Path, "/skills/hello/SKILL.md")
	}
	if sk.Description != "How agents use the hello-world plugin's hello tool" {
		t.Errorf("skills[0].description = %q, want the shipped wording", sk.Description)
	}
}

// TestCheckManifestRoutes pins the startup cross-check: the manifest is what the
// hub proxies by, the mounts are what the binary serves, and a manifest that
// renames a path without the route moving produces a plugin that looks healthy
// and answers nothing. Every mismatch has to say which side to fix.
func TestCheckManifestRoutes(t *testing.T) {
	tests := []struct {
		name       string
		m          *pluginapi.Manifest
		wantErr    string // substring of the joined error; "" means no error wanted
		wantAbsent string // substring that must NOT appear in the error
		// noSkills runs the check on a server that serves no skill tree, which is
		// how a plugin without skills is built.
		noSkills bool
	}{
		{
			name: "all three match the mounts",
			m:    routes("/api", "/mcp", "/ui/index.js"),
		},
		{
			name:       "api.basePath renamed",
			m:          routes("/apis", "/mcp", "/ui/index.js"),
			wantErr:    `api.basePath is "/apis"`,
			wantAbsent: "mcp.path",
		},
		{
			name:    "api section missing",
			m:       routes("", "/mcp", "/ui/index.js"),
			wantErr: `api.basePath`,
		},
		{
			name:    "mcp.path renamed",
			m:       routes("/api", "/mcp/v2", "/ui/index.js"),
			wantErr: `mcp.path is "/mcp/v2"`,
		},
		{
			name:    "mcp section missing",
			m:       routes("/api", "", "/ui/index.js"),
			wantErr: `mcp.path`,
		},
		{
			name:    "ui.entry outside the served prefix",
			m:       routes("/api", "/mcp", "/plugins/hello-world/index.js"),
			wantErr: `ui.entry is "/plugins/hello-world/index.js"`,
		},
		{
			name:    "ui.entry is the bare prefix",
			m:       routes("/api", "/mcp", "/ui"),
			wantErr: `ui.entry is "/ui"`,
		},
		{
			name:    "ui section missing",
			m:       routes("/api", "/mcp", ""),
			wantErr: `ui.entry`,
		},
		{
			// The skill tree is served under /skills/; a declaration pointing
			// elsewhere is a document the hub will never fetch successfully.
			name:       "skills[].path outside the served prefix",
			m:          routesWithSkills(declaredSkill("hello", "/static/hello.md")),
			wantErr:    `skills[0].path is "/static/hello.md"`,
			wantAbsent: "ui.entry",
		},
		{
			// Under the prefix is not yet enough: the document has to exist.
			name:       "skills[].path is not a served document",
			m:          routesWithSkills(declaredSkill("hello", "/skills/gone/SKILL.md")),
			wantErr:    `skills[0].path is "/skills/gone/SKILL.md"`,
			wantAbsent: "api.basePath",
		},
		{
			// A directory is not a document: the handler answers 404 for it, so
			// a manifest naming one points the hub at nothing.
			name:    "skills[].path is a directory",
			m:       routesWithSkills(declaredSkill("hello", "/skills/hello")),
			wantErr: `skills[0].path is "/skills/hello"`,
		},
		{
			name:    "skills[].path is a served document",
			m:       routesWithSkills(declaredSkill("hello", "/skills/hello/SKILL.md")),
			wantErr: "",
		},
		{
			// A plugin that declares skills while serving no tree at all points
			// every declaration at a 404.
			name:     "skills declared with no tree served",
			m:        routesWithSkills(declaredSkill("hello", "/skills/hello/SKILL.md")),
			wantErr:  "serves no skill documents",
			noSkills: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The tree holding the declared document, except where the case is
			// about a server that serves no skill tree at all.
			skills := testSkills()
			if tt.noSkills {
				skills = nil
			}
			err := CheckManifestRoutes(tt.m, skills)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("CheckManifestRoutes = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("CheckManifestRoutes = nil, want an error mentioning %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want it to mention %q", err, tt.wantErr)
			}
			// A mismatch must not drag the other checks' wording along, or the
			// message stops telling the author which line to edit.
			if tt.wantAbsent != "" && strings.Contains(err.Error(), tt.wantAbsent) {
				t.Errorf("error = %v, should not mention %q", err, tt.wantAbsent)
			}
		})
	}

	t.Run("two mismatches are both reported", func(t *testing.T) {
		// Both problems at once, so a copier who renamed two paths fixes both on
		// the first run instead of one per restart.
		err := CheckManifestRoutes(routes("/apis", "/mcp/v2", "/ui/index.js"), testSkills())
		if err == nil {
			t.Fatal("CheckManifestRoutes = nil, want both mismatches")
		}
		for _, want := range []string{`api.basePath is "/apis"`, `mcp.path is "/mcp/v2"`} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %v, want it to mention %q", err, want)
			}
		}
	})

	t.Run("two broken skills are both reported", func(t *testing.T) {
		// The same rule on the same list: both declarations are named, in order,
		// so one run says everything that is wrong.
		err := CheckManifestRoutes(routesWithSkills(
			declaredSkill("gone", "/skills/gone/SKILL.md"),
			declaredSkill("elsewhere", "/static/elsewhere.md"),
		), testSkills())
		if err == nil {
			t.Fatal("CheckManifestRoutes = nil, want both skill mismatches")
		}
		got := err.Error()
		for _, want := range []string{`skills[0].path is "/skills/gone/SKILL.md"`, `skills[1].path is "/static/elsewhere.md"`} {
			if !strings.Contains(got, want) {
				t.Errorf("error = %v, want it to mention %q", got, want)
			}
		}
		if strings.Index(got, "skills[0]") > strings.Index(got, "skills[1]") {
			t.Errorf("skill errors are not in declaration order: %q", got)
		}
	})
}

// TestCheckManifestRoutesShippedManifest runs the check against the manifest the
// template actually ships and embeds: it is the worked example every copier
// starts from, so it has to pass the check its own server applies.
func TestCheckManifestRoutesShippedManifest(t *testing.T) {
	m, err := pluginapi.Parse(plugintemplate.ManifestJSON)
	if err != nil {
		t.Fatalf("parse embedded manifest: %v", err)
	}
	if err := CheckManifestRoutes(m, plugintemplate.Skills()); err != nil {
		t.Errorf("the shipped manifest fails its own route check: %v", err)
	}
}

// TestShippedManifestIsValid checks the manifest the template ships with
// against the platform rules: it must parse, identify itself as the
// hello-world plugin, target a plugin API the host accepts, name the component
// its page renders, and fill a known slot.
func TestShippedManifestIsValid(t *testing.T) {
	m, err := pluginapi.Parse(plugintemplate.ManifestJSON)
	if err != nil {
		t.Fatalf("Parse(shipped manifest) = error, want none: %v", err)
	}
	if m.ID != "hello-world" {
		t.Errorf("manifest ID = %q, want %q", m.ID, "hello-world")
	}
	ok, err := pluginapi.Compatible(m.PluginAPI, pluginapi.HostAPIVersion)
	if err != nil {
		t.Fatalf("Compatible(%q, %q) = error, want none: %v", m.PluginAPI, pluginapi.HostAPIVersion, err)
	}
	if !ok {
		t.Errorf("Compatible(%q, %q) = false, want true", m.PluginAPI, pluginapi.HostAPIVersion)
	}
	if m.UI == nil {
		t.Fatal("manifest has no ui spec, want pages and slots to be set")
	}
	// The console imports the bundle once and resolves each page by the name in
	// ui.pages[].component, so the page has to name an export the bundle has.
	var page *pluginapi.Page
	for i := range m.UI.Pages {
		if m.UI.Pages[i].Path == "/" {
			page = &m.UI.Pages[i]
		}
	}
	if page == nil {
		t.Fatalf("manifest has no page at path %q: %+v", "/", m.UI.Pages)
	}
	if page.Component != "HelloPage" {
		t.Errorf(`page "/" component = %q, want "HelloPage"`, page.Component)
	}
	if got := m.UI.Slots["agent.panel"]; got != "HelloAgentPanel" {
		t.Errorf(`ui.slots["agent.panel"] = %q, want "HelloAgentPanel"`, got)
	}
}

// TestShippedManifestRejectsUnknownField checks that the shipped manifest is
// still parsed strictly: a key the schema does not know about must be rejected,
// not silently dropped.
func TestShippedManifestRejectsUnknownField(t *testing.T) {
	// Take the shipped manifest and append an "extra" member before the
	// closing brace.
	body := strings.TrimSpace(string(plugintemplate.ManifestJSON))
	if !strings.HasSuffix(body, "}") {
		t.Fatalf("shipped manifest does not end with '}': %q", body)
	}
	data := strings.TrimSuffix(body, "}") + `,"extra":1}`

	_, err := pluginapi.Parse([]byte(data))
	if err == nil {
		t.Fatal("Parse(manifest with unknown field) = nil error, want rejection")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Errorf("Parse error = %v, want it to contain %q", err, "unknown field")
	}
}
