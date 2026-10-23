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
// streamable-HTTP transport, mounted as a plain http.Handler. StateLess mode
// keeps no session between requests, which is what a plugin behind a load
// balancer needs — any replica can answer any request.
//
// version is the plugin's version, taken from the parsed manifest, so the
// endpoint reports the same version the manifest and the API do.
func NewHandler(version string) http.Handler {
	s := mcpserver.NewMCPServer(pluginName, version, mcpserver.WithToolCapabilities(false))

	s.AddTool(mcp.NewTool("hello",
		// The console lists tools under the qualified name, so the description
		// says it: a reader copying a call needs hello-world_hello, not hello.
		mcp.WithDescription("Greet the caller, or the agent named by name. AInsel exposes this tool as hello-world_hello."),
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

	return mcpserver.NewStreamableHTTPServer(s,
		mcpserver.WithStateLess(true),
		// The hub leaves the caller's context on the request it proxies, and the
		// transport builds a tool call's context from that request — so the caller
		// rides along to the tool and gets greeted by name. Reading the header is
		// all this does: a value that cannot be decoded leaves the context as it
		// came, because a caller must not lose a tool call over a header the hub
		// wrote.
		mcpserver.WithHTTPContextFunc(func(ctx context.Context, r *http.Request) context.Context {
			caller, ok := hub.CallerFromRequest(r)
			if !ok {
				return ctx
			}
			return hub.WithCaller(ctx, caller)
		}),
	)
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
	if name == "" {
		// With nothing named, the caller is who to greet — when there is one and
		// they have a name. A plugin reached without going through the hub has no
		// caller at all, and greets itself.
		if caller, ok := hub.CallerFromContext(ctx); ok && caller.Username != "" {
			return mcp.NewToolResultText("Hello, " + caller.Username + "!"), nil
		}
		return mcp.NewToolResultText("Hello from hello-world!"), nil
	}
	return mcp.NewToolResultText("Hello, " + name + "!"), nil
}
