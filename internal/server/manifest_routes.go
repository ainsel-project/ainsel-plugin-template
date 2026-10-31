package server

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	pluginapi "github.com/ainsel-project/ainsel/shared/api/plugin"
)

// The paths New mounts, written down a second time for the startup cross-check
// below. ServeMux patterns are read as literals, so they stay literal in New;
// these are the values a manifest has to agree with, and TestServerRoutes walks
// the same paths against the real mux.
const (
	// apiBasePath is the prefix the API routes live under (GET /api/hello,
	// GET and PUT /api/settings).
	apiBasePath = "/api"

	// mcpPath is where the MCP endpoint is mounted (any method).
	mcpPath = "/mcp"

	// uiPrefix is the prefix the UI bundle is served under (GET /ui/), so the
	// prefix a manifest's ui.entry has to sit under.
	uiPrefix = "/ui/"

	// skillsPrefix is the prefix the skill documents are served under
	// (GET /skills/), so the prefix a manifest's skills[].path has to sit under.
	skillsPrefix = "/skills/"
)

// CheckManifestRoutes reports whether a parsed manifest declares the paths New
// actually serves. Call it at startup, before the server starts, with the same
// skill tree New is built with (the Config.Skills value, nil when the plugin
// serves none).
//
// The hub proxies a plugin by what its manifest says, not by what its binary
// serves. Rename api.basePath, or mcp.path, or move ui.entry out from under
// /ui/, or declare a skill the binary does not hold, and the plugin still
// starts, still goes Ready and still answers on the old path — which nothing
// asks for any more. That is a dead API behind a healthy-looking pod, or a skill
// row whose body is whatever was fetched last; this check turns it into a
// startup error that names both sides of the mismatch.
//
// A plugin that genuinely wants a different path changes both sides: the
// manifest and the patterns in New. All problems are joined into one error, so
// a copier who renamed three paths fixes them in one edit instead of one per
// restart.
func CheckManifestRoutes(m *pluginapi.Manifest, skills fs.FS) error {
	var errs []error

	switch {
	case m.API == nil:
		errs = append(errs, fmt.Errorf(
			"manifest declares no api.basePath, but the server serves its API under %q: declare api.basePath %q in ainsel-plugin.json, or remove the API routes from internal/server/server.go",
			apiBasePath, apiBasePath))
	case m.API.BasePath != apiBasePath:
		errs = append(errs, fmt.Errorf(
			"manifest api.basePath is %q, but the server serves its API under %q: set api.basePath to %q in ainsel-plugin.json, or move the API routes in internal/server/server.go",
			m.API.BasePath, apiBasePath, apiBasePath))
	}

	switch {
	case m.MCP == nil:
		errs = append(errs, fmt.Errorf(
			"manifest declares no mcp.path, but the server mounts the MCP endpoint at %q: declare mcp.path %q in ainsel-plugin.json, or stop mounting it in internal/server/server.go and cmd/plugin/main.go",
			mcpPath, mcpPath))
	case m.MCP.Path != mcpPath:
		errs = append(errs, fmt.Errorf(
			"manifest mcp.path is %q, but the server mounts the MCP endpoint at %q: set mcp.path to %q in ainsel-plugin.json, or move the mount in internal/server/server.go",
			m.MCP.Path, mcpPath, mcpPath))
	}

	switch {
	case m.UI == nil:
		errs = append(errs, fmt.Errorf(
			"manifest declares no ui.entry, but the server serves the embedded UI bundle under %q: declare ui.entry \"/ui/index.js\" in ainsel-plugin.json, or serve no bundle at all",
			uiPrefix))
	case !strings.HasPrefix(m.UI.Entry, uiPrefix):
		errs = append(errs, fmt.Errorf(
			"manifest ui.entry is %q, but the server serves the UI bundle under %q: set ui.entry to a path under %q (e.g. \"/ui/index.js\"), or move the mount in internal/server/server.go",
			m.UI.Entry, uiPrefix, uiPrefix))
	}

	// A declared skill is a document the hub comes to read, so it has to be a
	// document this binary holds — not merely a path under the right prefix.
	for i, sk := range m.Skills {
		field := fmt.Sprintf("skills[%d].path", i)
		name := strings.TrimPrefix(sk.Path, skillsPrefix)
		switch {
		case skills == nil:
			errs = append(errs, fmt.Errorf(
				"manifest declares %s %q, but the server serves no skill documents: embed a skills tree and pass it as Config.Skills (see assets.go), or remove skills from ainsel-plugin.json",
				field, sk.Path))
		case !strings.HasPrefix(sk.Path, skillsPrefix):
			errs = append(errs, fmt.Errorf(
				"manifest %s is %q, but the server serves skill documents under %q: set %s to a path under %q (e.g. \"/skills/hello/SKILL.md\"), or move the mount in internal/server/server.go",
				field, sk.Path, skillsPrefix, field, skillsPrefix))
		case !servedDocument(skills, name):
			errs = append(errs, fmt.Errorf(
				"manifest %s is %q, but no document is served there: add the file at %q in the embedded skills tree, or point %s at a document the plugin serves",
				field, sk.Path, "skills/"+name, field))
		}
	}

	return errors.Join(errs...)
}

// servedDocument reports whether tree holds a file at name — the manifest path
// with skillsPrefix stripped, which is how serveTree looks it up. A missing
// file, a name fs.FS will not accept and a directory all answer no: none of them
// is a body the hub can store.
func servedDocument(tree fs.FS, name string) bool {
	info, err := fs.Stat(tree, name)
	return err == nil && !info.IsDir()
}
