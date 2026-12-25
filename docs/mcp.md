# MCP tools

A plugin's MCP tools reach AInsel's operators through AInsel's own MCP server and
its agents through a registry row the hub keeps for the plugin — one endpoint, one
login, no separate URL to wire up and no plugin URL to hand out. The plugin side is
one endpoint of its own.

## The endpoint

`internal/mcp/server.go` builds it with [mcp-go](https://github.com/mark3labs/mcp-go):

- **Streamable HTTP**, mounted at `/mcp` for any method — the transport uses
  GET, POST and DELETE on that single path. The manifest's `mcp.path` says the
  same thing to the hub, and `server.CheckManifestRoutes` refuses to start the
  process if the two ever disagree ([backend.md](backend.md)).
- **Stateless** (`WithStateLess(true)`): no session between requests, so any
  replica answers any request. That is what a plugin behind a Service/load
  balancer needs — no sticky sessions.
- For `pluginApi: "1.2"`, the HTTP handler is wrapped by the signed caller
  context verifier. A request without a valid `X-Ainsel-Context-Token` gets
  `401`; an unsigned legacy context cannot be used as a fallback.
- **Identity = plugin id + manifest version**: `NewMCPServer(pluginName,
  version)`. The *name* is the `pluginName` constant in
  `internal/mcp/server.go`, not a value read from the manifest — renaming your
  plugin means editing that constant (it is in the getting-started rename
  table). Only the *version* comes from the parsed manifest, so a client sees
  the same version here as in the manifest and the API.

## Two names, because two doors

One tool, two names — which one a caller types depends on how they arrive:

```
your tool:   hello                                    (plugin id: hello-world)
operator:    hello_world_hello                        AInsel's MCP server
agent:       hello                                   the plugin-hello-world row
```

Operators are served by AInsel's own MCP server, which registers each
operator-facing tool under the plugin id with its dashes turned into
underscores: `hello-world` + `hello` → `hello_world_hello`; a plugin
`mem0-cache` serving `get_entry` appears as `mem0_cache_get_entry`. Nothing else
differs about it — it takes the arguments its input schema describes, and the
call goes back through the hub with the caller's own bearer.

Agents are served by the hub's registry row for your plugin, named
`plugin-<id>` (`plugin-hello-world`) and maintained by the hub from the `Plugin`
resource — you never publish a plugin URL, and no plugin secret ever lands in an
agent pod. Through that row an agent sees the tool under its own name, `hello`.

Write tool names that read well with the operator prefix, and keep them clear of
AInsel's built-in tool names: a collision is skipped, not shadowing.

For the same reason the **description names no prefix** — `hello`'s reads
*"Greet the caller, or the agent named by name."* One description is served to
both audiences, and a qualified name copied by an operator would be a wrong
instruction for an agent, and the bare one the other way round.
`internal/mcp/server_test.go` pins that it names neither.

## Audience: who may reach a tool

`mcp.audience` in the manifest says it per tool, and the host enforces it — the
plugin has no say:

| Audience | Listed and callable through | Never |
|---|---|---|
| `agent` | the hub's agent endpoint | AInsel's MCP server, not even for an admin |
| `operator` | AInsel's MCP server | the agent endpoint |
| `both` (what an unlisted tool means) | both | — |

The template declares `hello` as `both` explicitly rather than relying on the
default: a tool that means "everyone" and a tool nobody thought about should not
look identical in the manifest.

## The tool

`hello`, one optional string argument `name`:

- `name` given → text result `Hello, <name>!`
- omitted (or empty, or not a string — the handler falls back rather than
  failing the call over a type) → the caller is greeted by name, from the context
  the hub forwarded
- a caller there is no name for — an agent's call, which carries a credential and
  an invocation id rather than a username → `Hello from hello-world!
  (invocation <id>)`, naming the invocation the call belongs to
- neither a caller nor an invocation → `Hello from hello-world!`

The first two are the same wording as `GET /api/hello`, so the two routes cannot
read as two different plugins.

### What the tool says about itself

`hello` carries `readOnlyHint: true`, `destructiveHint: false`,
`idempotentHint: true`, `openWorldHint: false`. Say them, do not leave them out:
a client deciding whether to ask before calling treats an absent hint as the
worst case, and the defaults for an unannotated tool are `readOnlyHint: false`
and `destructiveHint: true` — so a plugin that only ever reads would still be
presented as destructive. `internal/mcp/server_test.go` pins all four.

## How the hub drives it

Nothing outside the cluster talks MCP to your pod. The hub is the only MCP client
of a plugin, and there are three ways it comes through:

| Door | Who arrives | What the plugin sees |
|---|---|---|
| AInsel's MCP server (`GET /api/internal/plugin-tools`, `POST /api/v1/plugin-tools/call`) | operators — an MCP client of AInsel's, an IDE, a person | a **user** credential, no invocation id |
| the hub's agent endpoint (`POST /api/internal/plugins/<id>/agent-mcp`) | agent runtimes, through the `plugin-<id>` row | an **agent** credential and `X-Ainsel-Invocation-Id`, no context |
| the hub proxy (`/api/v1/plugins/<id>/mcp`) | a user's client pointed at your own endpoint | a user credential *and* the signed caller-context token |

**The list comes from the plugin, asked as the plugin.** AInsel's MCP server
polls the hub for the operator tool list (every 15 s by default) and the hub asks
each Ready plugin for its `tools/list` with a plugin-scoped signed token. The
token describes the plugin's own background identity, not an interactive user;
it can have no caller, but it still authenticates the request. Pre-1.2 plugins
continue to use the legacy request without a caller header.

**A call carries whoever made it.**

- An operator's call reaches the plugin with *their* credential, so a tool that
  returns caller-scoped data has to filter it through
  `POST /api/v1/plugin-context/visible` exactly like a backend route does
  ([backend.md](backend.md)).
- An agent's call gets a credential of kind `agent`, subject `agent:<name>`, and
  `X-Ainsel-Invocation-Id` when the runtime sent one — `^[A-Za-z0-9._:-]{1,128}$`;
  anything else is no id. That id is how you bind what the call stored to the
  invocation that stored it, and it is the only identity the call carries: there
  is no user context on it. `hello` answers such a call by naming the invocation
  back, because a greeting that only says where it came from cannot tell a header
  the runtime dropped from one it never sent.
- A call through the proxy carries the user's credential and their context, the
  same headers an `api` request gets.

For 1.2, the verified caller and invocation are staged onto the tool call's
context by the transport's context function in `internal/mcp/server.go` — a tool
is handed a context, not the request. `hub.InvocationIDFromRequest` validates the
legacy invocation header for pre-1.2 requests; signed requests use the verified
`invocationId` claim instead.

A tool-level failure is not a call failure: it comes back inside the result as
`isError` and the hub passes the result through unchanged — the caller sees a
failed call, not a broken plugin.

## Testing it locally

The endpoint speaks JSON-RPC over HTTP. For a 1.2 plugin, include the hub's
signed `X-Ainsel-Context-Token` header in addition to the content headers; a
request without it is a 401. The tests construct tokens directly:

```bash
curl -s -X POST localhost:8080/mcp \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -H "X-Ainsel-Context-Token: $SIGNED_CALLER_TOKEN" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"hello","arguments":{"name":"builder"}}}'
```

`internal/mcp/server_test.go` exercises initialize, `tools/list` and
`tools/call` end to end against an `httptest` server, including signed and
legacy requests.
