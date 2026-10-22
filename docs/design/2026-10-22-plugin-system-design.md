# Plugin System — Design

Status: draft, not yet planned. Date: 2026-10-22.

## Intent

AInsel is becoming the single place to operate everything an agent fleet
depends on. Some of those dependencies are external services that only
exist in a given installation — a mem0 memory server today, a RAG service
or similar tomorrow. Each would otherwise bring its own UI and its own
control surface, and the operator ends up juggling one dashboard per
service.

A **plugin** lets a third party (or the installation owner) integrate such a
service into AInsel without touching the AInsel repository:

- its views appear inside the AInsel console, with the native look,
  both as pages of their own and inside AInsel's existing pages;
- its backend bridges AInsel to the external service;
- its MCP tools are reachable through AInsel's MCP server, so anyone driving
  AInsel with an agent can drive the plugin too.

The motivating case: with a mem0 plugin, an operator looks at how agents
actually use memory (what each run searched for, what came back, what it
stored, which agents never touch memory) next to the agent's run transcript
and persona, and tunes the persona's instructions from there. Integration
inside AInsel is what makes this flow short: the plugin can relate its data
to AInsel's agents, runs and personas.

## Goals

1. A plugin is developed, built and released **outside the AInsel repo**
   (own repo, own container image) and **injected at AInsel runtime** — no
   AInsel rebuild to add, update or remove a plugin.
2. A plugin can contribute:
   - **pages** with their own navigation entries;
   - **views in named extension slots** in AInsel's existing pages
     (see [Extension slots](#extension-slots));
   - **MCP tools**, exposed through AInsel's MCP server (`services/mcp`)
     alongside AInsel's own tools;
   - a **backend API** its UI calls through the hub.
3. Plugin UI looks and feels native: same theme, typography and
   primitives as the console, no visual frame around it.
4. **Enterprise-ready guards**: only admins install plugins; plugins can be
   signed, and an installation can be configured to accept only signed
   plugins; plugin permissions are declared and enforced where the hub can
   enforce them; plugin writes are audited.
5. Plugin MCP tools are also usable by AInsel's own agents (agent images can
   attach them like any registered MCP server).
6. **Plugins are manageable through AInsel's MCP server**, so an admin can
   tell their agent "install that plugin", "disable it", "grant it access
   to group X".
7. **Documentation for third parties** to write their own plugins, and for
   admins to install and manage them.

## Non-goals

- **No plugin ships in this repo.** The mem0 plugin lives in its own repo
  (`ainsel-mem0-plugin`) and is a separate project. This repo gets the
  plugin system plus whatever minimal fixture plugin its own tests need.
- No plugin marketplace or catalogue, and AInsel never deploys plugin
  workloads itself (no Helm installs from inside AInsel). Considered and
  deferred by the owner as too complex for now. Deploying the plugin's
  chart stays with the admin's own tooling (Helm, ArgoCD, Flux).
- No build-time plugin bundling (npm packages or Go modules compiled into
  AInsel).
- No iframe-based UI isolation. Decided: native modules, guarded by
  signing and admin approval (see [Trust model](#trust-model)).
- Making every page extensible. Only the slots listed below exist in v1;
  more are added when a real plugin needs one.
- Changing how agents currently reach mem0 (`docs/adding-memory.md`). The
  mem0 plugin may later offer a better path; this design doesn't remove
  the old one.

## Anti-goals (would make this a failure even if it works)

- A plugin that looks bolted on — foreign styling, a frame, a separate
  login.
- A plugin's MCP tools only reachable from some separate endpoint, so a
  user connected to AInsel's MCP can't control what the plugin adds.
- Installing, upgrading or disabling a plugin requires rebuilding or
  redeploying AInsel itself.
- A plugin can be loaded without an admin's explicit action, or an
  unsigned plugin loads while the installation requires signatures.
- A broken or unreachable plugin breaks the console or the MCP server
  for everything else.

## Current state (what this builds on)

Facts from `main` at 1d2aada:

- **Frontend routes and nav are static.** All routes in
  `frontend/src/App.tsx`; nav sections in the hardcoded `SECTIONS` array in
  `frontend/src/layout/Spine.tsx`. The only runtime-loaded frontend input
  is `runtime-config.js`, written at container start
  (`frontend/docker-entrypoint-runtime-config.sh`), carrying auth settings.
- **MCP server registry is a DB table** (`mcp_servers`,
  `services/hub/internal/mcpservers/types.go`) with a `ManagedBy` field
  (`"user"` | `"helm"`). Agent images reference servers; the agent operator
  renders `MCP_SERVERS` / `MCP_SERVER_TOKENS` env, and the pi runtime
  connects to the listed URLs itself.
- **AInsel's MCP server** (`services/mcp`) is a stateless mcp-go
  streamable-HTTP server; tools are registered statically in
  `services/mcp/internal/mcp/server.go` and proxy to the hub REST API.
- **Run transcripts are persisted** in `task_conversations`, keyed by
  invocation id, including every tool call (name, arguments) and tool
  result (length-capped, secret-redacted). Rendered by
  `frontend/src/pages/observability/events/ConversationTranscript.tsx`.
  Retention is time-pruned.
- **Connectors** follow a CRD + operator pattern (`WebhookConnector`,
  reconciled by `operators/event-gateway`). No external service can
  self-register with the hub today.
- **Auth**: OIDC or local users; `ainsel_` user tokens carry the creating
  user's full permissions and **cannot be scoped** (`docs/access-control.md`).
  Authorization is group-based; platform admins bypass checks. Audit events
  exist (`frontend/src/api/auditEvents.ts`).

## Design

### What a plugin is

A plugin is a container (one or more, the plugin's choice) running in the
AInsel namespace, deployed by its own Helm chart or manifests. It serves:

1. **A manifest** at a well-known path (e.g. `GET /ainsel-plugin.json`):
   - identity: `id` (slug, used as namespace everywhere), display name,
     version, description;
   - `pluginApi`: the AInsel plugin API version range it targets;
   - `ui`: path of its UI entry module, its pages (route path relative to
     the plugin's namespace, nav label, nav section, icon), and the slots
     it fills (slot id → exported component name);
   - `api`: whether it exposes a backend API and under which base path;
   - `mcp`: path of its MCP endpoint (streamable HTTP), if any;
   - `permissions`: the AInsel permissions it needs (see
     [Permissions](#permissions)).
2. **A UI bundle**: an ES module the console loads at runtime.
3. **A backend API** (optional), reachable only through the hub.
4. **An MCP endpoint** (optional).

### Installation and discovery

- An admin installs a plugin by creating a **`Plugin` custom resource**
  pointing at the plugin's in-cluster Service (and naming the image/digest
  that signature checks apply to). This mirrors the existing
  `WebhookConnector` pattern. A plugin's own Helm chart may create the
  `Plugin` resource; applying that chart is the admin action.
- A controller (hub or an operator — builder's call, see
  [Left to the builder](#left-to-the-builder)) reconciles `Plugin`
  resources: verifies the signature (when required), fetches and
  validates the manifest, checks `pluginApi` compatibility, and records
  status (`Ready`, `SignatureRejected`, `Incompatible`, `Unreachable`, …)
  on the resource.
- Admins can **disable** an installed plugin from the console without
  deleting it. Disabled plugins contribute nothing (no nav, no slots, no
  MCP tools, no proxy).
- The console's admin area gets a **Plugins** page: installed plugins,
  status, version, signature state, granted permissions, enable/disable.

### Trust model

Decided by the owner: **native UI modules, guarded by signing and admin
approval.**

- **Signing.** Plugin images can be signed (cosign-style signatures
  against a configured set of trusted keys/identities). An installation
  setting `plugins.requireSignature` (Helm value; *my call:* default
  `true`, local/dev values set it `false`) makes the controller reject
  unsigned or untrusted plugins.
- **Binding the signature to what runs** (*my call*). The `Plugin`
  resource names the image by digest; the controller verifies that digest.
  The hub serves manifest, UI assets, API and MCP by **live proxy to the
  plugin's pods** (no extraction of artifacts from the image), and only
  forwards to endpoints whose running container image digest (pod
  `status.containerStatuses[].imageID`) matches a verified digest. A pod
  running anything else gets no traffic and the plugin status says why.
  No admission webhook is needed.
- **Admin-only installation**, as above.
- **Consequence to be stated in docs:** native plugin UI runs in the
  console's origin with the logged-in user's browser privileges. Signing
  and approval decide *which* code is trusted; they do not constrain
  trusted code in the browser. Declared permissions are enforced on the
  server side (backend proxy, MCP), not inside the browser.

### Permissions

- The manifest declares the AInsel permissions the plugin needs, as a
  small fixed vocabulary of read/write scopes over AInsel resources (e.g.
  `invocations:read`, `personas:read`, `personas:write`,
  `agents:read`, `observability:read`). Exact vocabulary is the builder's.
- The admin approves the declared set at install; a plugin upgrade that
  widens the set stays disabled until re-approved.
- **Enforcement is coarse and lives in one place** (*my call*). There is
  no fine-grained permission model in the hub today. Instead of adding one
  platform-wide, the hub keeps a single table mapping its API routes to
  `(resource, read|write)`, and a middleware rejects scoped-credential
  requests whose route isn't covered by the plugin's grants. On top of
  that, the normal group-based checks apply to whoever the credential
  stands for. Other credentials (sessions, `ainsel_` tokens) are untouched.
- When the hub forwards a request to a plugin backend (or a plugin MCP
  tool call), it passes a **short-lived, scoped credential** representing
  *the calling user ∩ the plugin's granted permissions*. The plugin uses it
  to call back into the hub API. The plugin never receives the user's
  session token or `ainsel_` token. This needs a new scoped-token
  mechanism in the hub (user tokens are unscoped today).
- Every write a plugin performs through the hub is recorded in the audit
  log attributed to *user via plugin*.

### Group awareness

Decided by the owner: **plugins are group-aware.** AInsel scopes
visibility by group; a plugin's data lives in an external service that
knows nothing about groups, so the plugin must apply AInsel's scoping
itself.

- The scoped credential carries the caller's identity and **group
  memberships with roles**; the SDK context exposes them, and the hub
  exposes them to plugin backends on every forwarded request.
- The hub offers plugins a **visibility lookup** over its API (e.g. "which
  of these agents / personas can this caller read?"), so plugins can
  filter by AInsel resources instead of re-implementing group logic. For
  mem0, memories are keyed by agent, so "visible memories" = memories of
  agents the caller can read.
- Plugin authors are responsible for filtering their own data by this
  context; plugin docs and the SDK make that the default path (e.g.
  helpers that take the context and return the allowed resource set).
  The test fixture plugin includes a visibility test that plugin authors
  can copy.
- **Background work without a user** (*my call*): a plugin has a service
  identity that by default can read nothing. An admin can grant it
  access per group (on the Plugins page); its scoped credential then
  carries only those groups. Platform-admin bypass never applies to a
  plugin identity.
- Plugin pages, nav and slots are installation-wide (the plugin is either
  installed or not); what they *show* is filtered per caller.

### Hub as front door

The hub reverse-proxies, per enabled plugin:

- `/plugins/<id>/ui/*` → the plugin's UI assets (bundle, styles, images);
- `/plugins/<id>/api/*` → the plugin's backend API, after authenticating
  the user, and attaching the scoped credential.

The browser only ever talks to AInsel. Plugins don't implement login.

Network policies restrict plugin pods to talking to the hub and to the
external services they declare (the chart of the plugin owns the latter;
AInsel's chart ships a sane default policy for pods labelled as plugins).

### Frontend runtime

- At startup the console fetches the list of enabled plugins and their
  manifests from the hub (`GET /api/v1/plugins`).
- Plugin pages are added to the router under `/p/<id>/…` and their nav
  entries merged into `Spine` sections.
- Plugin UI modules are loaded lazily (`import()` from
  `/plugins/<id>/ui/…`) the first time a page or slot needs them.
- **Shared dependencies:** plugins must not bundle their own React. The
  console provides React, React DOM and the plugin SDK to plugin modules
  (import map or equivalent — builder's call), so plugin components render
  inside the console's tree with the console's theme.
- Each plugin page/slot renders inside an **error boundary** with a
  loading and a failure state; a failing plugin shows a compact error in
  its own area and never breaks the host page.

### Plugin SDK

A small package (`@ainsel/plugin-sdk`) that plugin authors build against.
*My call:* it is built in this work as a pnpm workspace package in this
repo (it's the contract, not a plugin), consumed by the console and by
the test fixture plugin; publishing to npm happens later, when the owner
decides to push. The `ainsel-mem0-plugin` repo becomes its first external
consumer afterwards. It contains:

- TypeScript types for the manifest and for each slot's props;
- a `usePluginContext()` providing: the current user, a hub API client
  bound to the plugin's scoped access, a client for the plugin's own
  backend (`/plugins/<id>/api`), navigation helpers, and the theme;
- the console's design primitives and CSS tokens, so plugin views look
  native;
- the `pluginApi` version it implements.

The SDK's surface *is* the plugin API contract and is versioned (semver);
the manifest's `pluginApi` range is checked against what the console
provides.

### Extension slots

v1 slots, each receiving context props:

| Slot id | Where | Context passed |
|---|---|---|
| `observability.section` | Observability — an extra tab/section | time range, scope filters |
| `invocation.panel` | Run/event detail, next to the transcript | invocation id, agent name, transcript access |
| `agent.panel` | Agent detail | agent name |
| `persona.panel` | Persona detail / editor | persona id |

With the mem0 plugin these become: memory usage over time per agent
(observability), what a run searched/stored (invocation), how an agent
uses memory (agent), and memory usage alongside the instructions being
edited (persona).

A slot with no contributing plugin renders nothing. Multiple plugins in
one slot render in a stable order (builder's call: e.g. by plugin id).

### MCP

- **AInsel's MCP server aggregates plugin tools.** `services/mcp` keeps its
  static tools and additionally lists tools from each enabled plugin's MCP
  endpoint, exposed with a plugin-id prefix (e.g. `mem0_search`) so
  names can't collide. A user connected to AInsel's MCP sees AInsel's tools
  plus every enabled plugin's tools through one endpoint and one login.
- Calls to a plugin tool are forwarded to the plugin with the same scoped
  credential as backend calls, so the same permission checks and audit
  apply.
- The tool list follows plugin state: tools appear when a plugin becomes
  ready and disappear when it's disabled or removed (MCP
  `tools/list_changed` notification where the client supports it).
- An unreachable plugin drops its tools from the list; it never makes
  `tools/list` fail.
- **AInsel's own agents:** the controller also registers each enabled
  plugin's MCP endpoint in the `mcp_servers` registry with
  `ManagedBy = "plugin"` (read-only for users, removed with the plugin), so
  agent images can attach it like any other MCP server.
- **Agent calls also go through the hub** (*my call*). Today agents
  connect to registry URLs directly, which would skip permission checks
  and audit. For plugin entries, the registered URL is the hub's proxy
  (`/plugins/<id>/mcp`), not the plugin pod. The agent authenticates to the
  hub with a per-agent credential minted by the platform and injected via
  the existing `MCP_SERVER_TOKENS` mechanism. The hub forwards with a
  scoped credential representing *the agent ∩ the plugin's grants*. So the
  same checks and audit apply to agents and users alike.

### Plugin management API and MCP tools

The console's Plugins page and the MCP tools sit on the same hub REST API
(`/api/v1/plugins…`), admin-only, every write audited.

"Install" means **registering an already-deployed plugin**: creating the
`Plugin` resource that points at its Service and image digest. It does
not deploy the plugin's chart (see non-goals).

New tools in `services/mcp`, alongside AInsel's existing ones:

| Tool | Mode | What it does |
|---|---|---|
| `list_plugins` | read | Installed plugins: status, version, signature state, enabled. |
| `get_plugin` | read | One plugin: manifest, declared vs. granted permissions, group grants, status reason, contributed pages/slots/tools. |
| `install_plugin` | write | Register a deployed plugin (service, image digest). Starts disabled until permissions are approved. |
| `uninstall_plugin` | write | Remove the `Plugin` resource (the workload stays; the admin removes it with their tooling). |
| `enable_plugin` / `disable_plugin` | write | Toggle without uninstalling. |
| `approve_plugin_permissions` | write | Approve the plugin's declared permission set (also after an upgrade widened it). |
| `set_plugin_group_access` | write | Set which groups the plugin's background identity may read. |

*My call:* approval and group grants are allowed through MCP; they act as
the calling admin and are audited like any other admin write. Non-admins
get the read tools only for plugins visible to them.

Exact tool names follow the existing naming in `services/mcp` (builder's
call).

### Documentation

Shipped in `docs/` (and so in docs-site), in the style of
`docs/writing-a-connector.md`:

- **`writing-a-plugin.md`**: plugin author guide. What a plugin is,
  local development loop against a dev AInsel, the manifest, building UI
  with the SDK (pages, slots, native look), backend API and the scoped
  credential, MCP tools and naming, **group awareness** (how to filter
  data, the visibility lookup, the copyable visibility test), packaging as
  a Helm chart, signing the image, and a checklist. Uses the test fixture
  plugin as the worked example.
- **Reference pages**: manifest schema, `pluginApi` / SDK versioning,
  slot catalogue with props, permission vocabulary.
- **Admin docs**: installing, approving, signing setup
  (`plugins.requireSignature`, trusted keys), group grants, disabling,
  troubleshooting statuses. Added to the administrator guide.
- **`mcp.md`**: the new plugin management tools, and how plugin tools
  appear (prefix, lifecycle).

### Failure behaviour

- Plugin unreachable or crashing → its status goes non-ready, its nav
  entries are hidden or marked unavailable, its slots render a compact
  error, its MCP tools drop out. Nothing else is affected.
- Manifest invalid or `pluginApi` incompatible → plugin stays disabled with
  a clear status reason.
- Signature missing/invalid while required → plugin rejected with status
  reason; nothing from it is served.

## Additions (2026-10-22, from example plugins: forge integrations, memory)

- **Wider permission vocabulary.** Plugins that set up forge integrations
  need `connectors:read|write`, `triggers:read|write`,
  `mcp-servers:read|write` and `agent-images:write` (to attach MCP
  servers and skills to agents), on top of the agents / personas /
  skills / invocations / observability scopes. The route→permission table
  (phase 3) covers those routes.
- **Caller kind and admin flag.** The scoped credential states the caller
  kind — `user`, `agent`, or `plugin` (background) — and whether a user
  caller is a platform admin (e.g. for a plugin's setup wizard).
- **Tool audience.** Each plugin MCP tool declares an audience: `agent`,
  `operator`, or `both` (default `both`). AInsel's MCP server shows only
  `operator`/`both` tools; agents get only `agent`/`both` tools.
  *My call:* the audience is strict: `agent` tools are not callable through
  AInsel's MCP server, not even by admins.
- **Run attribution on plugin MCP calls.** The agent runtime
  (`pi/pi-extensions/ainsel-runner`) sends its invocation id on MCP calls;
  the hub forwards it to the plugin with the call, so a plugin can record
  "what did this run search for or store".
- **Plugin-shipped skills.** The manifest can declare skills; AInsel
  registers them like the plugin's MCP server (managed by the plugin,
  read-only for users) and removes them on uninstall.
- **Keyless signing.** Trusted identities include keyless cosign
  signatures (Fulcio issuer + GitHub Actions workflow identity), not only
  fixed public keys.
- **Admin-only pages.** Optional `visibility: admin` on manifest pages.
- **Uninstall leaves created resources.** Docs state that agents,
  triggers, connectors etc. a plugin created through the API stay after
  uninstall.
- New manifest fields (tool audience, skills, page visibility) arrive as
  plugin API `1.1`; `1.0` manifests stay valid.
- **Parked:** a durable per-run subject (repo, number, title, kind) on
  invocations, filterable. A hub feature in its own right, not part of
  the plugin system; to be planned separately later.

## Constraints

- Third-party development: everything a plugin author needs is the
  manifest schema, the SDK, and docs. No access to AInsel internals.
- Single namespace, single Helm chart for AInsel (existing deployment model).
- Follow repo conventions: CRDs in `shared/api`, Go types and CRD YAML both
  updated together (they are decoupled), Conventional Commits, one topic per
  PR when this later becomes PRs.
- Local only for now: work stays in local branches; **nothing is pushed to
  GitHub** until the owner says so.

## Left to the builder

- Whether the `Plugin` controller lives in the hub or in an operator
  (e.g. alongside `operators/event-gateway`).
- Manifest schema details and well-known path; exact permission
  vocabulary.
- Mechanism for sharing React/SDK with plugin modules (import map,
  global, or other) and how plugin CSS is scoped.
- Scoped-credential format (e.g. short-lived JWT signed by the hub) and
  how the hub validates it on callback.
- Signature verification library and how trusted keys/identities are
  configured.
- Slot ordering, loading and error-state visuals (reuse console
  primitives).
- How `services/mcp` discovers enabled plugins (hub API poll vs. watch).
- The minimal fixture plugin used for tests (lives under test fixtures,
  not shipped).
- How to split the work into PRs later (one topic per PR).
