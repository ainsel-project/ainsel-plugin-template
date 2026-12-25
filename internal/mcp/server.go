// Package mcp is the plugin's MCP endpoint: the tools the plugin offers to the
// agents that call it, over the MCP streamable-HTTP transport. internal/server
// mounts it at /mcp without a method pattern, so the transport's GET, POST and
// DELETE requests on that one path all reach it.
package mcp

import (
	"context"
	"net/http"

	"github.com/ainsel-project/ainsel-plugin-template/internal/hub"
	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

// pluginName is the MCP server identity: the plugin id, spelled here rather than
// read from the manifest (only the version comes from there). It has to equal the
// manifest's id, which is also the prefix AInsel puts on tool names — rename the
// plugin, rename this.
const pluginName = "hello-world"

// NewHandler builds the MCP endpoint: the plugin's one tool over the
// streamable-HTTP transport. A verifier optionally enforces the signed 1.2
// caller-context contract when the handler is mounted directly; the normal
// server wiring applies the same protection while routing.
// StateLess mode
// keeps no session between requests, which is what a plugin behind a load
// balancer needs — any replica can answer any request.
//
// version is the plugin's version, taken from the parsed manifest, so the
// endpoint reports the same version the manifest and the API do.
func NewHandler(version string, verifiers ...*hub.ContextVerifier) http.Handler {
	s := mcpserver.NewMCPServer(pluginName, version, mcpserver.WithToolCapabilities(false))

	s.AddTool(mcp.NewTool("hello",
		// The name a caller types depends on who they are: an operator reaches this
		// tool through AInsel's MCP server as `hello_world_hello`, an agent through
		// the hub's registry row as plain `hello`. One description serves both, so it
		// names no prefix — the qualified form an operator copied would be a wrong
		// name for an agent, and the bare one the other way round.
		mcp.WithDescription("Greet the caller, or the agent named by name."),
		mcp.WithString("name", mcp.Description("Agent to greet. Omit it to be greeted by the plugin itself.")),
		// The hints are stated rather than left to the defaults, which read as
		// destructive: a client deciding whether to ask before calling treats an
		// absent hint as the worst case. `hello` reads nothing it does not
		// compute and writes nothing at all, and the same arguments always give
		// the same greeting.
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithOpenWorldHintAnnotation(false),
	), hello)

	var handler http.Handler = mcpserver.NewStreamableHTTPServer(s,
		mcpserver.WithStateLess(true),
		// The transport builds a tool call's context from the request. For 1.2 the
		// verifier has already staged the verified caller and invocation; the legacy
		// headers remain the fallback for pre-1.2 requests. Reading them here keeps
		// the tool's context consistent with the HTTP request without trusting an
		// unsigned value after verification.
		mcpserver.WithHTTPContextFunc(func(ctx context.Context, r *http.Request) context.Context {
			if caller, ok := hub.CallerFromRequest(r); ok {
				ctx = hub.WithCaller(ctx, caller)
			}
			if id := hub.InvocationIDFromRequest(r); id != "" {
				ctx = hub.WithInvocationID(ctx, id)
			}
			return ctx
		}),
	)
	if len(verifiers) > 0 && verifiers[0] != nil {
		return verifiers[0].Wrap(handler)
	}
	return handler
}

// hello answers a tools/call for `hello`: it greets the agent named by the name
// argument, or the caller the hub forwarded, or reports where the greeting came from
// when there is neither — the same wording GET /api/hello uses, so the two routes
// cannot read as two different plugins.
func hello(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	// GetString falls back for a missing argument; an argument present but not a
	// string falls back too, rather than failing the call over a type. An empty
	// string is no name either, so it is folded into the same case.
	name := req.GetString("name", "")
	if name != "" {
		return mcp.NewToolResultText("Hello, " + name + "!"), nil
	}

	// With nothing named, the caller is who to greet — when there is one and they
	// have a name.
	if caller, ok := hub.CallerFromContext(ctx); ok && caller.Username != "" {
		return mcp.NewToolResultText("Hello, " + caller.Username + "!"), nil
	}

	// Nothing named and no user to greet: this is a call the hub made for an agent,
	// whose request carries the invocation it belongs to rather than a username. That
	// id is the only thing to identify the call by, and naming it back is what tells
	// the caller the header arrived — a greeting that only says where it came from
	// cannot tell a header that was dropped from one the runtime never sent.
	if id := hub.InvocationIDFromContext(ctx); id != "" {
		return mcp.NewToolResultText("Hello from hello-world! (invocation " + id + ")"), nil
	}

	// Neither: a plugin reached without going through the hub has no caller and no
	// invocation, and greets itself.
	return mcp.NewToolResultText("Hello from hello-world!"), nil
}
