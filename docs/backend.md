# The backend

One Go binary serves everything the manifest points at, on one port. Route
patterns live in `internal/server/server.go`:

| Route | Methods | Serves |
|---|---|---|
| `/ainsel-plugin.json` | GET | The embedded manifest, byte for byte, `application/json` — the hub compares and stores this body, so it is never re-encoded. |
| `/healthz` | GET | `ok` — the liveness and readiness probe target. |
| `/ui/*` | GET | The embedded UI bundle. Directories are 404, never listed. |
| `/api/hello` | GET | `{ "message": …, "version": … }` — see below. |
| `/mcp` | GET, POST, DELETE | The MCP endpoint (any method — the streamable-HTTP transport uses all three on one path). |

Anything else is a 404: a plugin owns its namespace and has nothing to fall
back on. Requests whose path contains a `..` segment are rejected before
routing, so path tricks cannot reach a different route.

The mount prefix comes from the manifest: `api.basePath` (`/api`) is where the
hub mounts the API at `/plugins/<id>/api`.

## GET /api/hello

The one example route, mirroring the MCP tool:

- `?agent=<name>` → `{"message":"Hello, <name>!","version":"0.1.0"}`
- no `agent` → `{"message":"Hello from hello-world!","version":"..."}`
- any method other than GET → 405 (the route pattern `"GET /api/hello"` is
  what enforces it; the handler itself is method-agnostic)

The `version` is the manifest's version, taken from the parsed manifest at
startup, so the manifest, this route and the MCP endpoint can never disagree.

## Plain handlers, hub-agnostic

Handlers are plain `http.Handler`s with no hub-specific assumptions — that is
what lets `make run` serve the exact same code the hub proxies to. Config
arrives the normal way: `PORT` (default 8080); per-install, non-secret values
come from chart values → env, secrets from Kubernetes Secrets the chart
references.

## Behind the hub

Only the hub talks to the plugin (the NetworkPolicy enforces it — see
[packaging.md](packaging.md)). On each forwarded request the hub
authenticates the caller and attaches a **short-lived scoped credential**
representing *the calling user ∩ the plugin's granted permissions* (or, for
agent calls, *the agent ∩ the grants*). The plugin never sees the user's
session or `ainsel_` token, and uses that credential to call back into the hub
API; every write the plugin performs is audited as *user via plugin*.

Two consequences for your code:

- **Never store the caller's credential** — it is per-request and scoped to it.
- **Filter by the caller.** AInsel scopes visibility by group and your data
  lives outside AInsel, so *you* apply the scoping: plugin pages are
  installation-wide, what they show is filtered per caller.

Neither is implementable as code yet: the credential format, the forwarded
headers, the group context shape and the visibility lookup are all undefined
contracts —
[issue #1](https://github.com/ainsel-project/ainsel-plugin-template/issues/1)
and
[issue #4](https://github.com/ainsel-project/ainsel-plugin-template/issues/4).
That is why there is no `internal/hub/` package and no visibility test in this
template: the template does not invent contracts. Each issue says what the
hello-world will add once its contract lands
([open-contracts.md](open-contracts.md)).

## Adding a route

1. Write the handler in `internal/api/` with its table-driven test.
2. Mount it in `internal/server/server.go` under the `api.basePath` prefix.
3. If it needs hub data, that is the contract above — track it, don't guess it.
