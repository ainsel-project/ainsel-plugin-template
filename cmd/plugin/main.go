// Command plugin runs the hello-world plugin: it serves the embedded manifest,
// a health check, the embedded UI bundle and skill documents, the backend API and
// the MCP endpoint from one port.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	plugintemplate "github.com/ainsel-project/ainsel-plugin-template"
	"github.com/ainsel-project/ainsel-plugin-template/internal/hub"
	"github.com/ainsel-project/ainsel-plugin-template/internal/mcp"
	"github.com/ainsel-project/ainsel-plugin-template/internal/server"
	"github.com/ainsel-project/ainsel-plugin-template/internal/settings"
	pluginapi "github.com/ainsel-project/ainsel/shared/api/plugin"
)

// shutdownTimeout bounds the graceful shutdown, so a stuck request cannot hold
// the pod past the point Kubernetes wants it gone.
const shutdownTimeout = 10 * time.Second

// Request timeouts for the server. Without them a connection that opens and
// never finishes its request (Slowloris) holds a goroutine and a fd forever,
// and a plugin has no other client than the hub to negotiate that with.
//
// WriteTimeout is the ceiling on one response, an open SSE stream included, so
// a plugin whose tool call streams for longer raises it (or moves the long
// stream to its own handler) rather than losing the call at 30s.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("plugin: %v", err)
	}
}

func run() error {
	// Parse the embedded manifest once, at startup: a template whose manifest
	// does not validate is broken at its root, and the version the API reports
	// comes from it so the two can never disagree.
	m, err := pluginapi.Parse(plugintemplate.ManifestJSON)
	if err != nil {
		return fmt.Errorf("embedded manifest is invalid: %w", err)
	}

	// The manifest is what the hub proxies by and the mounts are what this
	// binary serves; if a rename moved one and not the other, or a declared skill
	// is not a document the binary holds, the plugin would start Ready and answer
	// nothing. Refuse to start instead.
	if err := server.CheckManifestRoutes(m, plugintemplate.Skills()); err != nil {
		return fmt.Errorf("manifest paths do not match the routes the server mounts: %w", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Where the plugin reaches the hub to ask about the caller. In the cluster the
	// chart sets it to the hub's Service; unset — a plugin run on its own — there is
	// no hub to reach and the plugin answers what it can without one.
	hubClient := hub.NewClient(os.Getenv("HUB_URL"))

	// The admin-owned values of the managed-agents pattern, tagged with the
	// manifest's version so every shipped default carries the version that
	// produced it. In memory here: a plugin that persists its rows keeps them
	// in its own store (docs/managed-agents.md). A real plugin also runs the
	// startup pass here — adopt stale un-edited defaults, then reconcile.
	settingsStore := settings.New(m.Version)
	var contextVerifier *hub.ContextVerifier
	if required, _ := pluginapi.AtLeast(m.PluginAPI, "1.2"); required {
		contextVerifier = hub.NewContextVerifier(m.ID)
	}

	srv := &http.Server{
		Addr:              ":" + port,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		Handler: server.New(server.Config{
			ManifestJSON:    plugintemplate.ManifestJSON,
			UI:              plugintemplate.UI(),
			Skills:          plugintemplate.Skills(),
			MCP:             mcp.NewHandler(m.Version),
			Version:         m.Version,
			Hub:             hubClient,
			Settings:        settingsStore,
			ContextVerifier: contextVerifier,
		}),
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		log.Printf("plugin %s listening on %s", m.ID, srv.Addr)
		// ErrServerClosed is the expected result of Shutdown, not a failure.
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
			return
		}
		serveErr <- nil
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		log.Printf("signal received, shutting down (up to %s for in-flight requests)", shutdownTimeout)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
