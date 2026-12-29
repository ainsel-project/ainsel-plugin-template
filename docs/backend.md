# The backend

One Go binary serves everything the manifest points at, on one port. Route
patterns live in `internal/server/server.go`:

| Route | Methods | Serves |
|---|---|---|
| `/ainsel-plugin.json` | GET (HEAD too) | The embedded manifest, byte for byte, `application/json` — the hub compares and stores this body, so it is never re-encoded. |
| `/healthz` | GET (HEAD too) | `ok` — the liveness and readiness probe target. |
| `/ui/*` | GET (HEAD too) | The embedded UI bundle. Directories are 404, never listed. |
| `/skills/*` | GET (HEAD too) | The skill documents the manifest declares, as `text/markdown` — the hub fetches each `skills[].path` from here. Directories are 404, never listed. |
| `/api/hello` | GET (HEAD too) | `{ "message": …, "version": … }`, plus `caller` and `lastInvocation` when there is a caller to report. For 1.2 needs a valid signed caller token and `X-Ainsel-Credential`; without the credential it answers `401 {"error":"missing credential"}`. |
| `/api/settings` | GET, PUT | The per-role settings of the managed-agents pattern ([managed-agents.md](managed-agents.md)): GET lists every `(role, field)` with its effective value, dirty flag and shipped default; PUT applies a batch of edits (marking them dirty) or resets, refusing a bad batch whole with field-level errors. Needs the credential, and an admin caller on top: no credential is the same 401, a non-admin is `403 {"error":"admin required"}`. No store configured (`Config.Settings` nil) leaves the route unmounted — a 404. |
| `/mcp` | any method | The MCP endpoint: mounted without a method pattern, because the streamable-HTTP transport uses GET, POST and DELETE on this one path. For 1.2 it requires the signed caller token. |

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

The one example route, mirroring the MCP tool. It answers a question about the
caller, so it starts by asking whether there is one ([The 401
rule](#the-401-rule-no-credential-no-answer)): a request with no
`X-Ainsel-Credential` is a `401`, not a greeting from the plugin itself.

- `?agent=<id>` → `{"message":"Hello, <id>!","version":"0.1.0"}` — an agent id
  (`metadata.name`), which is what the hub matches agents by and what the
  `agent.panel` slot hands the plugin
- no `agent`, caller has a name → `{"message":"Hello, <username>!",…}` with
  `caller`
- no `agent`, no caller to greet → `{"message":"Hello from hello-world!",…}`
- `HEAD` → the same route answers, 200 with no body (ServeMux routes `HEAD` to
  the `GET` pattern)
- any other method → 405 with `Allow: GET, HEAD` (the route pattern
  `"GET /api/hello"` is what enforces it; the handler itself is method-agnostic)

The `version` is the manifest's version, taken from the parsed manifest at
startup, so the manifest, this route and the MCP endpoint can never disagree.

Two fields appear only when there is something to report:

- **`caller`** — `{ "username": …, "groups": [ {id, name, role} ] }`, read from
  the verified caller in the signed context token. It is absent when there is no
  interactive caller to report. The subject, the permissions and the admin flag are left out on
  purpose: the reply carries a greeting, and a caller who wants their own
  identity can ask `GET /api/v1/plugin-context` — which the hub answers for the
  plugin's own credential too.
- **`lastInvocation`** — the most recent run of the agent identified by `?agent=`,
  read from the hub. Absent when there was no agent to look up, no hub to ask,
  or the hub answered that this caller may not see that agent (or that it is not
  there). A hub that did not answer at all is not a missing field: that is a
  502.

Those two fields are the reason `internal/hub/` exists, and they are the whole
point of the rest of this page.

## GET/PUT /api/settings

The skeleton of the managed-agents pattern's only edit surface: the values an
admin owns for the agents the plugin created, global per role ([managed-agents.md](managed-agents.md)).
The response is always the full set — every `(role, field)`, edited folded over
the shipped defaults — so a console renders the page without knowing which
fields exist; a PUT takes a batch and applies it whole or not at all, a refused
edit answering with one `fields[]` entry per bad field rather than writing half
a form. The store behind it is `internal/settings/` — in memory here, persisted
where the plugin's own records live.

Both methods are the admin's: the credential rule of the section below applies
first (a request with no credential cannot be anybody's edit), and past it a
caller the hub did not describe as an admin reads nothing — these values shape
every agent the plugin created. Saving does not reconcile here: that is the
reconcile pass's trigger to hang on, described in the pattern doc.

## Behind the hub

The hub is the only client allowed by the NetworkPolicy (see
[packaging.md](packaging.md)), but that is defence in depth, not authentication.
For a `pluginApi: "1.2"` plugin the hub signs a caller-context token for every
API and MCP request; the plugin verifies that token before using any caller
claims. Public manifest, health, UI and skill routes do not require it.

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
| `X-Ainsel-Credential` | `ainselp_<jwt>` — a short-lived credential standing for the caller, for calling the hub back. **api and mcp requests made by an authenticated user, and every MCP call the hub makes for an agent** (there it is kind `agent`, subject `agent:<name>`). |
| `X-Ainsel-Context-Token` | HS256 JWT signed with this plugin's key: issuer `ainsel-hub`, audience and `pluginId` equal to the plugin id, and a short `exp`. This is the 1.2 identity. |
| `X-Ainsel-Context` | Legacy base64url JSON caller context, retained for pre-1.2 plugins. A 1.2 plugin never uses it as an identity fallback. |
| `X-Ainsel-Invocation-Id` | Legacy agent invocation header, `^[A-Za-z0-9._:-]{1,128}$`. For 1.2 the invocation comes from the signed token's `invocationId` claim. |

The hub strips incoming `X-Ainsel-*` headers before adding its own. The plugin
also removes the legacy identity headers after verifying a 1.2 token, so a
spoofed header cannot override the verified caller. The signed token carries
the same caller fields as the old context blob:

The token's claims have this shape (the old context blob used the same field
names):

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
for a request the hub did not start as part of an invocation. `internal/hub/context_token.go` verifies the HS256 signature, `iss`, `aud`,
`pluginId`, `kid`, and `exp` (with five seconds of clock skew), then stages the
verified caller and invocation on the request context. `hub.CallerFromRequest`
prefers that verified caller. Missing, malformed, or invalid tokens are 401;
there is no unsigned-context fallback. The pre-1.2 decoder still treats a bad
legacy header as "no caller" for compatibility. The MCP endpoint stages the
verified caller and invocation onto the tool call's context.

### The 401 rule: no verified caller, no answer

For a 1.2 plugin, a missing or invalid `X-Ainsel-Context-Token` is rejected by
the server with `401` before the API or MCP handler runs. This happens even if
an unsigned `X-Ainsel-Context`, credential, or invocation header is present.
After a valid token, the existing scoped-credential rule still applies to API
routes that call the hub: `GET /api/hello` and `/api/settings` answer
`401 {"error":"missing credential"}` when the credential is absent. The
credential is used for the hub callback; it is not caller identity.

With a valid signed caller but no credential, the API route stops rather than
greeting as the plugin itself. With a valid signed caller and credential, the
verified groups, permissions, admin flag, and invocation are available to the
handler and MCP tool. A non-user caller's `isAdmin` claim is cleared during
verification.

### The credential, and calling the hub back

`ainselp_<jwt>` is an HS256 JWT the hub mints per request: issuer
`ainsel-hub-plugin`, audience `plugin:<pluginId>`, **valid for 5 minutes**, and
scoped to *the caller's permissions ∩ this plugin's approved permissions*. It
represents a caller, not a session: **never store it** — not in a database, not
in a log line, not in an error message.

Call the hub with it as a bearer token, on the hub's own address:

- **`HUB_URL`** is where the plugin finds the hub — the chart value `hub.url`,
  default `http://hub:8080`. Plugins are installed in AInsel's own
  namespace, so that is the hub's Service and port; an empty `HUB_URL` means
  hub calls are disabled, which is how the plugin still runs standalone.
- `hub.NewClient` returns no client for an empty address, and every caller
  skips the call instead of failing it.
- `hub.Client.GetJSON` sends `Authorization: Bearer <credential>` and reports a
  non-2xx as a `*hub.StatusError`, so "you may not see this" (an opaque 404
  for a resource the caller may not read, 403 for a gate on the caller such as
  an unapproved permission) stays distinguishable from "the hub is not
  answering" (transport error, 5xx).

`GET /api/hello` is the worked example: with an agent named and a credential to
spend it asks the hub for that agent's last invocation. A 404 means the caller
cannot see that agent — the hub answers an agent it may not read exactly like one
that does not exist (ainsel#390) — and a 403 that the plugin's credential may not
ask at all. Either way the field is left out and the greeting still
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
| `GET /api/v1/plugin-context` | none — a plugin always sees its own caller context |
| `POST /api/v1/plugin-context/visible` | the `:read` permission of the resource type asked about |
| `agents`, `agent-images`, `connectors`, `triggers`, `mcp-servers`, `personas`, `skills` | `<resource>:read` / `<resource>:write` |
| `invocations`, events and errors, `observability`, `stats`, `queue` | `invocations:read` / `observability:read`, read-only |
| everything else | not available to a plugin credential (403) |

A route you may reach but lack the permission for is a
`403 {"error":"plugin lacks permission <perm>"}`; a route outside the table is a
`403 {"error":"route not available to plugin credentials"}`, and a path that
`path.Clean` would rewrite (`..`, `.`, `//`) is not in the table at all. Every
non-GET/HEAD call you do make is audited as `plugin_api_write`, with the caller's
subject and `<pluginId> <METHOD> <path>` — a write through this credential is a
public statement, so declare the permissions you use and nothing more.

### Visibility: filter by the caller

AInsel scopes visibility by group and your data lives outside AInsel, so *you*
apply the scoping: plugin pages are installation-wide, what they show is
filtered per caller.

- **Interactive (a user behind the request):** the caller and their groups are
  already verified from the signed token. To ask "which of these may this caller read?",
  post `{"resourceType","names"}` to `POST /api/v1/plugin-context/visible`
  with the request's own credential — `resourceType` is one of `agent`,
  `agent-image`, `connector`, `trigger`, `mcp-server`, `persona`, `skill`
  (1–500 names), and the answer is `{"visible":[…]}`, deduped, in the order you
  asked. You need that resource's `:read` permission to ask.

  ```
  POST <hubURL>/api/v1/plugin-context/visible
  Authorization: Bearer <X-Ainsel-Credential>

  {"resourceType":"agent","names":["a1","a2","a3"]}
  → {"visible":["a1"]}
  ```

  Then return exactly what the hub listed. Your own records are not the filter:
  a name the hub did not list is a name this caller does not get, whether or not
  your database has it.
- **Background (no user behind the call):** there is no forwarded credential to
  reuse, so the plugin mints its own —
  `POST /api/internal/plugins/<id>/credentials`. That endpoint answers *only*
  when the request arrives from a pod IP in your Plugin's
  `status.verifiedEndpoints` — i.e. a pod actually running the digest AInsel
  registered; anything else gets a 403. It returns
  `{"token":"ainselp_…","expiresAt":"<RFC3339>"}`, and the credential it mints
  is kind `plugin`, subject `plugin:<id>`, and carries **only the groups listed
  in `spec.groupAccess`** (chart value `plugin.groupAccess`) as a `writer` in
  each — with none granted it reads only public resources, which is the correct
  default rather than a broken install. That identity is what makes background
  work a question an admin can answer: "this plugin reconciles agents, grant it
  these groups".

**Both credentials last five minutes.** The per-request one is minted for the
request and expires; the background one comes back with an `expiresAt` for the
same reason. Fetch one when you need it — per job, per request — rather than
caching it aggressively and finding out mid-call that it is gone. Neither ever
belongs in a database, a log line or an error message.

### The test that proves you asked

Filtering by the caller is easy to intend and easy to get quietly wrong, so the
test is the part that makes it real. AInsel ships one written to be copied:
`visibility_test.go` in the `hello` fixture
([`services/hub/internal/plugintest/hello/`](https://github.com/ainsel-project/ainsel/blob/main/services/hub/internal/plugintest/hello/))
— "it needs nothing from this package except `New`, so paste it next to your
handler and change the names".

It runs a fake hub with a small group model — one credential may read `a1`,
another `a1` and `a2`, nobody may read `a3` — and asserts both halves: the answer
contains nothing the hub did not list, **and** the hub was asked with the
caller's bearer, exactly once. The second assertion is the one that catches the
real bug: a handler that answers from the plugin's own identity passes the first
half and fails that one.

Nothing in the template lists platform resources yet — `GET /api/hello` reads one
agent's last invocation through the hub with the request's own credential, which
is the same rule applied to a single row — so `visibility_test.go` has no route
here to guard. Copy it in beside the first route that lists anything.

Nothing in the template mints a background credential either: the hello-world has
no background work to do, so `internal/hub/` stops at the per-request client.

## Adding a route

1. Write the handler in `internal/api/` with its table-driven test, and answer
   `401 {"error":"missing credential"}` when `hub.CredentialFromRequest` comes
   back empty.
2. Mount it in `internal/server/server.go` under the `api.basePath` prefix.
3. Read the caller with `hub.CallerFromRequest`; call back with
   `hub.CredentialFromRequest` and the client from `hub.NewClient(os.Getenv("HUB_URL"))`.
   Treat a verified caller, credential, and hub response as the request contract;
   missing or invalid signed tokens are rejected by the 1.2 middleware before the
   handler, and a missing credential remains a 401 on caller-facing routes.
4. If it lists anything of the caller's, filter it through
   `POST /api/v1/plugin-context/visible` and copy `visibility_test.go` next to
   the handler.
