package server

import (
	"strings"
	"testing"

	plugintemplate "github.com/ainsel-project/ainsel-plugin-template"
	"github.com/ainsel-project/ainsel-plugin-template/internal/manifest"
)

// routes builds a manifest that declares the paths New mounts, with one field
// left for a test to break.
func routes(apiBase, mcpPath, uiEntry string) *manifest.Manifest {
	m := &manifest.Manifest{ID: "hello-world", DisplayName: "Hello World", Version: "0.1.0", PluginAPI: "1.0"}
	if apiBase != "" {
		m.API = &manifest.APISpec{BasePath: apiBase}
	}
	if mcpPath != "" {
		m.MCP = &manifest.MCPSpec{Path: mcpPath}
	}
	if uiEntry != "" {
		m.UI = &manifest.UISpec{Entry: uiEntry}
	}
	return m
}

// TestCheckManifestRoutes pins the startup cross-check: the manifest is what the
// hub proxies by, the mounts are what the binary serves, and a manifest that
// renames a path without the route moving produces a plugin that looks healthy
// and answers nothing. Every mismatch has to say which side to fix.
func TestCheckManifestRoutes(t *testing.T) {
	tests := []struct {
		name       string
		m          *manifest.Manifest
		wantErr    string // substring of the joined error; "" means no error wanted
		wantAbsent string // substring that must NOT appear in the error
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckManifestRoutes(tt.m)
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
		err := CheckManifestRoutes(routes("/apis", "/mcp/v2", "/ui/index.js"))
		if err == nil {
			t.Fatal("CheckManifestRoutes = nil, want both mismatches")
		}
		for _, want := range []string{`api.basePath is "/apis"`, `mcp.path is "/mcp/v2"`} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %v, want it to mention %q", err, want)
			}
		}
	})
}

// TestCheckManifestRoutesShippedManifest runs the check against the manifest the
// template actually ships and embeds: it is the worked example every copier
// starts from, so it has to pass the check its own server applies.
func TestCheckManifestRoutesShippedManifest(t *testing.T) {
	m, err := manifest.Parse(plugintemplate.ManifestJSON)
	if err != nil {
		t.Fatalf("parse embedded manifest: %v", err)
	}
	if err := CheckManifestRoutes(m); err != nil {
		t.Errorf("the shipped manifest fails its own route check: %v", err)
	}
}
