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

## Naming: the plugin id prefixes your tools

Each plugin's tools are qualified with the plugin id as a prefix, so names from
different plugins cannot collide:

```
your tool:  hello          (plugin id: hello-world)
in AInsel:  hello-world_hello
```

The naming is the contract; the tool list that applies it is phase 6
([issue #9](https://github.com/ainsel-project/ainsel-plugin-template/issues/9)).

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

**Not yet.** The endpoint here is complete and testable today; AInsel does not
aggregate plugin tools into its own MCP server yet, and the manifest fields that
would scope them — a per-tool audience, and skills a plugin ships — are not
committed in AInsel either. That whole area is AInsel phase 6, tracked as
[issue #9](https://github.com/ainsel-project/ainsel-plugin-template/issues/9);
until it lands nothing lists `hello-world_hello`, and no AInsel agent calls
`/mcp` on your behalf.

What the hub proxy does provide is the mount: a request to
`/api/v1/plugins/<id>/mcp` reaches `mcp.path` with the same stripped-and-rebuilt
headers as an `api` request — credential and caller context included when there
is a user behind the call ([backend.md](backend.md)). The transport, the auth and
the path are real today; only the registry in front of them is missing.

What the tool does with the caller it is handed is defined: the hub leaves
`X-Ainsel-Context` on the request, the streamable-HTTP transport stages it on the
tool call's context, and `hello` greets that caller by name when no agent is
named. A caller the plugin cannot decode is no caller, not a failed call.

## Testing it locally

The endpoint speaks JSON-RPC over HTTP; no client needed for a smoke test:

```bash
curl -s -X POST localhost:8080/mcp \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"hello","arguments":{"name":"builder"}}}'
```

`internal/mcp/server_test.go` exercises initialize, `tools/list` and
`tools/call` end to end against an `httptest` server.
