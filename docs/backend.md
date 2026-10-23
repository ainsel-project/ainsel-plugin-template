# The backend

One Go binary serves everything the manifest points at, on one port. Route
patterns live in `internal/server/server.go`:

| Route | Methods | Serves |
|---|---|---|
| `/ainsel-plugin.json` | GET (HEAD too) | The embedded manifest, byte for byte, `application/json` — the hub compares and stores this body, so it is never re-encoded. |
| `/healthz` | GET (HEAD too) | `ok` — the liveness and readiness probe target. |
| `/ui/*` | GET (HEAD too) | The embedded UI bundle. Directories are 404, never listed. |
| `/api/hello` | GET (HEAD too) | `{ "message": …, "version": … }` — see below. |
| `/mcp` | any method | The MCP endpoint: mounted without a method pattern, because the streamable-HTTP transport uses GET, POST and DELETE on this one path. |

Anything else is a 404: a plugin owns its namespace and has nothing to fall
back on. Requests whose path contains a `..` segment are rejected before
routing, so path tricks cannot reach a different route.

### 404 and 405 mean different things

- **404** — no route is mounted at that path.
- **405** (with an `Allow` header) — the path is mounted, the method is not.
  `POST /api/hello` gets this; `POST /nope` gets a 404.

`HEAD` is not a third case: Go's `http.ServeMux` routes a `HEAD` request to the
`GET` pattern, so every GET-only route above answers `HEAD` with 200 and an
empty body. `/mcp` is the opposite: no method pattern means every method reaches
the MCP handler, which then decides what to answer.

The mount prefix comes from the manifest: `api.basePath` (`/api`) is where the
hub mounts the API at `/plugins/<id>/api`. Because the hub routes by the
manifest and not by the binary, the two have to agree: `server.CheckManifestRoutes`
compares the parsed manifest with the paths above at startup and the process
refuses to start if they disagree, rather than running Ready with an API nobody
proxies to ([structure.md](structure.md)).

## GET /api/hello

The one example route, mirroring the MCP tool:

- `?agent=<name>` → `{"message":"Hello, <name>!","version":"0.1.0"}`
- no `agent` → `{"message":"Hello from hello-world!","version":"..."}`
- `HEAD` → the same route answers, 200 with no body (ServeMux routes `HEAD` to
  the `GET` pattern)
- any other method → 405 with `Allow: GET, HEAD` (the route pattern
  `"GET /api/hello"` is what enforces it; the handler itself is method-agnostic)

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
