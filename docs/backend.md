# The backend

One Go binary serves everything the manifest points at, on one port. Route
patterns live in `internal/server/server.go`:

| Route | Methods | Serves |
|---|---|---|
| `/ainsel-plugin.json` | GET (HEAD too) | The embedded manifest, byte for byte, `application/json` — the hub compares and stores this body, so it is never re-encoded. |
| `/healthz` | GET (HEAD too) | `ok` — the liveness and readiness probe target. |
| `/ui/*` | GET (HEAD too) | The embedded UI bundle. Directories are 404, never listed. |
| `/api/hello` | GET (HEAD too) | `{ "message": …, "version": … }`, plus `caller` and `lastInvocation` when there is a caller to report — see below. |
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
hub mounts the API at `/api/v1/plugins/<id>/api`. Because the hub routes by the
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

Two fields appear only when there is something to report:

- **`caller`** — `{ "username": …, "groups": [ {id, name, role} ] }`, read from
  the context the hub forwarded. Absent when no caller came with the request,
  which is what a standalone run looks like. The subject, the permissions and
  the admin flag are left out on purpose: the reply carries a greeting, and a
  caller who wants their own identity can ask
  `GET /api/v1/plugin-context` — which the hub answers for the plugin's own
  credential too.
- **`lastInvocation`** — the most recent run of the agent named by `?agent=`,
  read from the hub. Absent when there was no agent to look up, no credential
  to look up as, no hub to ask, or nothing the caller is allowed to see.

Those two fields are the reason `internal/hub/` exists, and they are the whole
point of the rest of this page.

## Behind the hub

Only the hub talks to the plugin (the NetworkPolicy enforces it — see
[packaging.md](packaging.md)). The hub authenticates the caller, and then hands
your handler a request that says who it came from and how to call back.

### What the hub sends you

The hub's mount is `/api/v1/plugins/<id>/{ui,api,mcp}/<rest>`; `api` requests
arrive at your `api.basePath`. Before forwarding, the hub **strips** every
header a caller could have forged or smuggled — `Authorization`, `Cookie`,
`Proxy-Authorization`, `Forwarded`, `X-Real-Ip`, and every `X-Ainsel-*` and
`X-Forwarded-*` — and then **adds** its own:

| Header | Value |
|---|---|
| `X-Ainsel-Plugin-Id` | The plugin id the hub routed by. |
| `X-Ainsel-Forwarded-Prefix` | `/api/v1/plugins/<id>/<surface>` — the mount it came through. The request path is already rewritten to the plugin-relative one (`/api/hello`, not the mount), so this is only for building a URL back out. |
| `X-Ainsel-Credential` | `ainselp_<jwt>` — a short-lived credential for calling the hub back. **api and mcp requests made by an authenticated user only.** |
| `X-Ainsel-Context` | The caller, as JSON in base64url without padding. Same condition. |

So a header that arrives with an `X-Ainsel-` prefix came from the hub, and its
absence is normal: a request with no user behind it (and a plugin run on its
own) has neither.

`X-Ainsel-Context` decodes to:

```json
{
  "pluginId": "hello-world",
  "kind": "user",
  "sub": "…",
  "username": "…",
  "isAdmin": false,
  "permissions": ["invocations:read"],
  "groups": [{ "id": "…", "name": "…", "role": "reader" }],
  "invocationId": ""
}
```

`kind` is `user`, `agent` or `plugin`; `permissions` is the plugin's approved
set — the ceiling on what this caller gets through it; `invocationId` is empty
for a request the hub did not start as part of an invocation. Read it with
`hub.CallerFromRequest` (`internal/hub/caller.go`), which treats a missing or
undecodable header as "no caller" — never a 500, because the plugin does not
own that header and must not blame the caller for it. The MCP endpoint stages
the same caller onto the tool call's context, so a tool can greet the caller
too.

### The credential, and calling the hub back

`ainselp_<jwt>` is an HS256 JWT the hub mints per request: issuer
`ainsel-hub-plugin`, audience `plugin:<pluginId>`, **valid for 5 minutes**, and
scoped to *the caller's permissions ∩ this plugin's approved permissions*. It
represents a caller, not a session: **never store it** — not in a database, not
in a log line, not in an error message.

Call the hub with it as a bearer token, on the hub's own address:

- **`HUB_URL`** is where the plugin finds the hub — the chart value `hub.url`,
  default `http://hub-backend:8080`. Plugins are installed in AInsel's own
  namespace, so that is the hub's Service and port; an empty `HUB_URL` means
  hub calls are disabled, which is how the plugin still runs standalone.
- `hub.NewClient` returns no client for an empty address, and every caller
  skips the call instead of failing it.
- `hub.Client.GetJSON` sends `Authorization: Bearer <credential>` and reports a
  non-2xx as a `*hub.StatusError`, so "you may not see this" (403) stays
  distinguishable from "the hub is not answering" (transport error, 5xx).

`GET /api/hello` is the worked example: with an agent named and a credential to
spend it asks the hub for that agent's last invocation. A 403 or 404 means the
caller cannot see that agent — the field is left out and the greeting still
arrives, because the caller asked for a greeting and got one. Anything else
means the hub did not answer, and the reply is a 502
`{"error":"hub unavailable"}` rather than a greeting that quietly dropped
something.

### What your credential may reach

The hub's plugin route gate is **default-deny**: a plugin credential is only
accepted on routes the table names, and each one needs the matching permission
on your credential. In summary:

| Routes | Permission needed |
|---|---|
| `GET /api/v1/plugin-context`, `POST /api/v1/plugin-context/visible` | none — a plugin always sees its own caller context |
| `agents`, `agent-images`, `connectors`, `triggers`, `mcp-servers`, `personas`, `skills` | `<resource>:read` / `<resource>:write` |
| `invocations`, events and errors, `observability`, `stats`, `queue` | `invocations:read` / `observability:read`, read-only |
| everything else | not available to a plugin credential (403) |

A route you may reach but lack the permission for is a 403 naming the
permission. Every non-GET write you do make is audited as *user via plugin*
against the plugin id.

### Visibility: filter by the caller

AInsel scopes visibility by group and your data lives outside AInsel, so *you*
apply the scoping: plugin pages are installation-wide, what they show is
filtered per caller.

- **Interactive (a user behind the request):** the caller and their groups are
  already in `X-Ainsel-Context`. To ask "which of these may this caller read?",
  post `{"resourceType","names"}` to `POST /api/v1/plugin-context/visible`
  with the request's own credential — `resourceType` is one of `agent`,
  `agent-image`, `connector`, `trigger`, `mcp-server`, `persona`, `skill`
  (1–500 names), and the answer is `{"visible":[…]}`, deduped, in the order you
  asked. You need that resource's `:read` permission to ask.
- **Background (no user behind the call):** there is no forwarded credential to
  reuse, so the plugin mints its own —
  `POST /api/internal/plugins/<id>/credentials`. That endpoint answers *only*
  when the request arrives from a pod IP in your Plugin's
  `status.verifiedEndpoints` — i.e. a pod actually running the digest AInsel
  registered; anything else gets a 403. It returns
  `{"token":"ainselp_…","expiresAt":"<RFC3339>"}`, and the credential it mints
  is kind `plugin`, subject `plugin:<id>`, and carries **only the groups listed
  in `spec.groupAccess`** (chart value `plugin.groupAccess`) as a `writer` in
  each. Use that token the same way — bearer, 5 minutes, then mint another —
  and call `POST /api/v1/plugin-context/visible` with it to decide what a
  background job may touch.

Nothing in the template mints a background credential yet: the hello-world has
no background work to do, so `internal/hub/` stops at the per-request client.

## Adding a route

1. Write the handler in `internal/api/` with its table-driven test.
2. Mount it in `internal/server/server.go` under the `api.basePath` prefix.
3. Read the caller with `hub.CallerFromRequest`; call back with
   `hub.CredentialFromRequest` and the client from `hub.NewClient(os.Getenv("HUB_URL"))`.
   Treat "no caller", "no credential" and "no hub" as answers, not failures.
