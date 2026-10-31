// Package server wires the plugin's HTTP surface: the manifest it describes
// itself with, the health check the deployment probes, the embedded UI bundle
// the console loads, the skill documents agents read, the backend API, and the
// MCP endpoint. Everything is served from one mux on one port, which is what a
// plugin container is.
package server

import (
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/ainsel-project/ainsel-plugin-template/internal/api"
	"github.com/ainsel-project/ainsel-plugin-template/internal/hub"
	"github.com/ainsel-project/ainsel-plugin-template/internal/settings"
)

// Config is what the server needs to serve. ManifestJSON, UI and Skills are the
// embedded assets from the root package; MCP is the streamable-HTTP handler,
// nil until the plugin has one, in which case /mcp is simply not there.
type Config struct {
	// ManifestJSON is the manifest body served at GET /ainsel-plugin.json,
	// byte for byte.
	ManifestJSON []byte

	// UI is the built UI bundle, served under GET /ui/. Nil serves no UI.
	UI fs.FS

	// Skills is the plugin's skill documents, served under GET /skills/ at the
	// paths the manifest's skills[] names. Nil serves none, which is how a
	// plugin with no skill is built. A plugin that manages agents serves the
	// text its settings hold at these paths rather than the embedded bytes —
	// the hub re-fetches every declared skill on each sync pass, so an admin
	// edit lands without any push (docs/managed-agents.md).
	Skills fs.FS

	// Settings is the store behind GET/PUT /api/settings — the admin-owned
	// values of the managed-agents pattern. Nil leaves the routes a 404, which
	// is how a plugin with no managed agents is built.
	Settings *settings.Store

	// MCP is the MCP endpoint, mounted at /mcp for any method. Nil leaves the
	// path a 404.
	MCP http.Handler

	// Version is the plugin's version, reported by the API. It comes from the
	// manifest, so the two cannot disagree.
	Version string

	// Hub is the hub the API calls back to — for the caller's data the plugin does
	// not have of its own. Nil leaves those calls out, which is how a plugin run on
	// its own (with no HUB_URL) answers: the same routes, less to report.
	Hub *hub.Client
}

// New builds the handler for every route the plugin serves. Unknown paths are
// 404 — a plugin owns its namespace and has nothing to fall back on.
func New(cfg Config) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /ainsel-plugin.json", func(w http.ResponseWriter, r *http.Request) {
		// The hub compares and stores this body, so it is written as-is
		// rather than re-encoded from a parsed manifest.
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(cfg.ManifestJSON)
	})

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})

	if cfg.UI != nil {
		mux.Handle("GET /ui/", serveTree("/ui", cfg.UI, nil))
	}

	if cfg.Skills != nil {
		mux.Handle("GET /skills/", serveTree("/skills", cfg.Skills, skillContentTypes))
	}

	mux.HandleFunc("GET /api/hello", api.Hello(cfg.Version, cfg.Hub))

	if cfg.Settings != nil {
		// The sub-mux carries the method patterns, so a wrong method on the
		// mounted path is still a 405 with an Allow header.
		mux.Handle("/api/settings", api.Settings(cfg.Settings))
	}

	if cfg.MCP != nil {
		// No method pattern: the streamable-HTTP transport uses GET, POST and
		// DELETE on the same path.
		mux.Handle("/mcp", cfg.MCP)
	}

	// ServeMux answers a request whose path is not clean with a redirect to the
	// cleaned path, which turns "/ui/../ainsel-plugin.json" into a redirect that
	// does serve the manifest. Such requests are rejected here instead, before
	// any route gets to rewrite them.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if slices.Contains(strings.Split(r.URL.Path, "/"), "..") {
			http.NotFound(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// skillContentTypes pins the Content-Type of the files whose meaning depends on
// it: the hub stores what it fetches from a manifest's skills[].path as a
// markdown document, and a body served as sniffed text/plain reads as the wrong
// file. Anything not listed is left to net/http's own detection.
var skillContentTypes = map[string]string{
	".md": "text/markdown; charset=utf-8",
}

// serveTree serves tree under prefix (written without its trailing slash) and
// never lists a directory. Neither the UI bundle nor the skill documents have an
// index document, so the stock file server would answer a directory with a
// listing advertising what the plugin embeds; a directory is treated like any
// other missing file and is a 404.
func serveTree(prefix string, tree fs.FS, contentTypes map[string]string) http.Handler {
	files := http.StripPrefix(prefix, http.FileServerFS(tree))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The dot-dot guard in New has already run, so this path has no ".."
		// segment to outsmart the lookup below. Cleaning it puts the name in
		// the form fs.FS wants: "/skills/guide/" and "/skills/guide" both become
		// "guide", which is the directory that must not be listed.
		name := path.Clean("/" + strings.TrimPrefix(r.URL.Path, prefix))
		if name == "/" {
			http.NotFound(w, r)
			return
		}
		if info, err := fs.Stat(tree, strings.TrimPrefix(name, "/")); err == nil && info.IsDir() {
			http.NotFound(w, r)
			return
		}
		if ct := contentTypes[strings.ToLower(path.Ext(name))]; ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		files.ServeHTTP(w, r)
	})
}
