# MCP tools

A plugin's MCP tools reach AInsel's users and agents through AInsel's own MCP
server — one endpoint, one login, no separate URL to wire up. The plugin side
is one endpoint of its own.

## The endpoint

`internal/mcp/server.go` builds it with [mcp-go](https://github.com/mark3labs/mcp-go):

- **Streamable HTTP**, mounted at `/mcp` for any method — the transport uses
  GET, POST and DELETE on that single path. The manifest's `mcp.path` says the
  same thing to the hub, and `server.CheckManifestRoutes` refuses to start the
  process if the two ever disagree ([backend.md](backend.md)).
- **Stateless** (`WithStateLess(true)`): no session between requests, so any
  replica answers any request. That is what a plugin behind a Service/load
  balancer needs — no sticky sessions.
- **Identity = plugin id + manifest version**: `NewMCPServer(pluginName,
  version)`. The *name* is the `pluginName` constant in
  `internal/mcp/server.go`, not a value read from the manifest — renaming your
  plugin means editing that constant (it is in the getting-started rename
  table). Only the *version* comes from the parsed manifest, so a client sees
  the same version here as in the manifest and the API.

## Naming: AInsel prefixes your tools

AInsel lists each plugin's tools with the plugin id as a prefix, so names from
different plugins cannot collide:

```
your tool:  hello          (plugin id: hello-world)
in AInsel:  hello-world_hello
```

That is a second reason the `id` must be a short, stable slug
([manifest.md](manifest.md)). Write the qualified name into the tool
description — the template says *"AInsel exposes this tool as
hello-world_hello"* — because that is the string a reader needs when they copy
a call. `internal/mcp/server_test.go` pins it.

## The tool

`hello`, one optional string argument `name`:

- `name` given → text result `Hello, <name>!`
- omitted (or empty, or not a string — the handler falls back rather than
  failing the call over a type) → `Hello from hello-world!`

Same wording as `GET /api/hello`, so the two routes cannot read as two
different plugins.

### What the tool says about itself

`hello` carries `readOnlyHint: true`, `destructiveHint: false`,
`idempotentHint: true`, `openWorldHint: false`. Say them, do not leave them out:
a client deciding whether to ask before calling treats an absent hint as the
worst case, and the defaults for an unannotated tool are `readOnlyHint: false`
and `destructiveHint: true` — so a plugin that only ever reads would still be
presented as destructive. `internal/mcp/server_test.go` pins all four.

## How AInsel uses it

- **Aggregation (phase 6):** AInsel's MCP server lists each enabled plugin's
  tools alongside its own; calls are forwarded to the plugin with the same
  scoped credential as backend calls, so the plugin's permission grants and
  the audit log apply. Tools appear when the plugin is ready and drop out when
  it is disabled or unreachable — an unreachable plugin never makes
  `tools/list` fail.
- **AInsel's own agents:** the controller registers each enabled plugin's MCP
  endpoint in the `mcp_servers` registry (`ManagedBy = "plugin"`, read-only,
  removed with the plugin) so agent images can attach it. The registered URL is
  the hub proxy (`/plugins/<id>/mcp`), not the pod, so agents pass the same
  permission checks and audit as users — there the credential represents
  *the agent ∩ the plugin's grants*.

None of that aggregation exists yet (phase 6); the endpoint here is complete
and testable today. What is not defined is what the plugin *learns* about the
caller from the forwarded credential — same
[issue #1](https://github.com/ainsel-project/ainsel-plugin-template/issues/1)
as the backend's hub callback.

## Testing it locally

The endpoint speaks JSON-RPC over HTTP; no client needed for a smoke test:

```bash
curl -s -X POST localhost:8080/mcp \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"hello","arguments":{"name":"builder"}}}'
```

`internal/mcp/server_test.go` exercises initialize, `tools/list` and
`tools/call` end to end against an `httptest` server.
