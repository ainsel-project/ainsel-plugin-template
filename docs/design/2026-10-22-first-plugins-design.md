# First Plugins & Plugin Template — Design

Status: draft. Date: 2026-10-22.
Builds on: `docs/superpowers/specs/2026-10-22-plugin-system-design.md`
(the plugin system) and its phase-1 plan.

## Intent

The plugin system gives AInsel a way to integrate external services without
touching the AInsel repo. This design covers the **first four plugin repos**
that use it:

| Repo | What it is |
|---|---|
| `ainsel-project/ainsel-plugin-template` | The canonical skeleton a plugin author copies, with a working **hello-world** plugin and the author documentation. |
| `ainsel-project/ainsel-plugin-forgejo` | Forgejo integration: quick-setup of the refiner/developer/reviewer agents, and a view of what those agents did and are doing on Forgejo. |
| `ainsel-project/ainsel-plugin-github` | Same as Forgejo, for GitHub (github.com **or** GitHub Enterprise Server, one per install). |
| `ainsel-project/ainsel-plugin-memory` | A simple, read-only look into mem0 from inside AInsel. |

All four repos are empty today. The deliverable of this round is, per repo,
an **initial commit**: for the template, the skeleton + hello-world +
docs; for each of the three plugins, a README and an implementation plan
(the plugin code follows from executing that plan later).

### Why

- **Forge plugins.** AInsel agents already work on Forgejo and GitHub
  (the owner's dev instance: 3 Forgejo connectors, 3 GitHub-App connectors,
  ~40 hand-written triggers, mostly the same pattern copied per connector).
  Setting this up is repetitive, and seeing *what the agents did* means
  leaving AInsel for the forge. The plugin makes setup a wizard and puts the
  agents' forge work — with time and cost — inside AInsel, one click away
  from the issue/PR itself.
- **Memory plugin.** The motivating case of the plugin system: see how
  agents use memory without leaving AInsel.
- **Template.** Plugins should be integrated *the same way*. A template
  with a full hello-world is the shortest path to that, for our own three
  plugins and for third parties.

## Goals

1. **Template**: a repo you can copy and have a working plugin that
   exercises every integration point — manifest, a page, a slot, a backend
   API route that calls back into the hub, an MCP tool, Helm chart with the
   `Plugin` resource, signed image release — plus author docs.
2. **Uniform shape**: the three plugins share the template's layout, build,
   chart and release mechanics. Differences live only in their domain code.
3. **Forge plugins — work view**: show what AInsel agents did and are doing
   on the forge, grouped by repo → issue → PR → runs, with time and cost,
   and a direct link to the issue/PR on the forge everywhere.
4. **Forge plugins — quick setup**: a wizard that wires the agent trio,
   connector, triggers and forge MCP server, creating new or reusing
   existing AInsel resources at each step.
5. **Memory plugin**: browse/search mem0 memories per agent, see a run's
   memory activity next to its transcript, see memory usage on agent and
   persona pages.
6. One implementation plan per plugin repo, executable with
   superpowers:subagent-driven-development.

## Non-goals

- Tracking forge activity AInsel did not touch. An issue/PR appears in the
  forge plugins only because an AInsel run was triggered by it.
- Mirroring forge state (PR merged/closed, CI) beyond what AInsel already
  saw in events. Later, if wanted.
- Creating GitHub Apps, Forgejo bot users, tokens or webhooks on the forge.
  The admin creates them by hand; the wizard takes their values as input.
- Editing or deleting mem0 memories (read-only in v1).
- One GitHub plugin install serving github.com and GHES at the same time.
- A shared Go/TS library between the plugins in v1. They copy the template;
  extraction can follow once duplication is real.
- Publishing the SDK to npm, or any marketplace (unchanged from the parent
  design).

## Anti-goals

- The plugins look or behave differently from each other in how they are
  built, deployed, configured or released.
- The forge view makes you go to GitHub/Forgejo to find *which* issue or PR
  an agent touched — it must always link straight there.
- The wizard silently duplicates agents/connectors the admin already has.
- The hello-world is a toy that silently skips an integration point, so
  the first real plugin discovers the gap. (Points whose AInsel contract
  isn't defined yet are left out *on purpose* and tracked as template
  issues — see §2.)

## Current state (facts this builds on)

From the owner's ainsel-dev instance and the AInsel repo (worktree
`plugin-system-design`, commit 23f4f37):

- **Every forge event already names its subject.** Event summaries carry
  `repository`, `issue.number/title`, `pull_request.number/title`, `sender`,
  `action`, `type`. Invocations carry `eventId`, `connector`, `triggerName`,
  `agentName`, status, start/end, duration.
- **Cost per issue already exists.** `tasklogs` rows store `repo` and
  `issue_number` per invocation; `GET /api/v1/observability/metrics/tokens/*`
  and the MCP `get_token_usage` aggregate by agent × repo × issue × model
  with `costUsd` (270 of 284 rows on dev carry an issue number).
- **Issues and PRs share one number space per repo** on both forges. Agents
  link PR → issue by convention: title `feat(#264): …`, branch
  `feat/264-…`, "closes #264" in the body.
- **Current dev setup** (what the wizard reproduces):
  - Forgejo: one `WebhookConnector` per org (`X-Forgejo-Signature`), bot
    users `refine-agent`, `dev-agent`, `review-agent`; triggers per
    connector: issue opened/reopened (label `do-not-refine` excluded) →
    refiner; `@refine-agent`/`@dev-agent`/`@review-agent` mentions in
    comments (bots excluded as authors) → the respective agent; PR opened →
    reviewer; CI-failure sender (`maestro-bot`) → developer. MCP server
    `forgejo-mcp-server` with `FORGEJO_PAT`.
  - GitHub: one connector **per App** (`ainsel-refiner`, `ainsel-developer`,
    `ainsel-reviewer`, `X-Hub-Signature-256`); triggers filter on
    `sender.login` / `*.user.login` in an allow-list of the owner + the
    `[bot]` logins; issue opened (label `epic` excluded) → refiner; mentions
    → respective agent; PR opened/reopened/ready_for_review/synchronize
    (non-draft) → reviewer. MCP server `github` (`api.githubcopilot.com/mcp`,
    `GITHUB_TOKEN`).
  - GitHub auth: agents act as GitHub Apps via a **skill + env variable**
    (App credentials in env, the skill explains how to mint tokens). No
    GitHub MCP server is used by the agents, because App auth doesn't work
    with the hosted GitHub MCP. AInsel itself has no GitHub App support.
  - mem0: agents use it **via MCP** (`mem0` server in the registry), so
    memory searches/stores appear in run transcripts as tool calls.
    (`docs/adding-memory.md` in AInsel still describes the older `curl`
    approach.)
  - Connector webhook secrets are **generated by the hub** on
    `POST /api/v1/connectors` and returned once; they are not supplied.
- **Plugin system status**: phase 1 (CRD, manifest package, reconciler,
  admin API) in progress. Manifest: `GET /ainsel-plugin.json`, `pluginApi`
  `1.0`, closed permission vocabulary (`agent-images:read`, `agents:read|write`,
  `invocations:read`, `observability:read`, `personas:read|write`,
  `skills:read|write`) and slots (`observability.section`,
  `invocation.panel`, `agent.panel`, `persona.panel`). Proxy (phase 4),
  SDK/console runtime (phase 5), MCP aggregation (phase 6) and fixture
  plugin + author guide (phase 7) are not built yet.

## Design

### 1. The standard plugin shape (template)

*Stack (my call, owner did not object):* Go for backend + MCP, matching
AInsel; TypeScript + React for UI against `@ainsel/plugin-sdk`; Helm for
packaging; GitHub Actions + cosign for release.

One plugin = **one container image, one Go binary** (*my call*) that serves
everything the manifest points at:

```
ainsel-plugin-<name>/
├── README.md                 what it does, install, configure, develop
├── ainsel-plugin.json        the manifest (source of truth; embedded in binary)
├── cmd/plugin/main.go        HTTP server: manifest, UI assets, API, MCP, health
├── internal/
│   ├── hub/                  hub API client using the scoped credential from each request
│   ├── api/                  backend API handlers (under manifest api.basePath)
│   ├── mcp/                  MCP tools (mcp-go, streamable HTTP, under manifest mcp.path)
│   └── <domain>/             plugin-specific logic
├── ui/                       pnpm + Vite library build → ES module
│   ├── src/index.tsx         exports page + slot components named in the manifest
│   └── package.json          react, react-dom, @ainsel/plugin-sdk as peer/external
├── chart/                    Helm chart: Deployment, Service, Plugin CR, NetworkPolicy, values
├── Dockerfile                multi-stage: ui build → go build (UI embedded) → distroless
├── Makefile                  dev, test, build, image, chart-lint
├── .github/workflows/        ci.yml (test, lint, build); release.yml (image by digest, cosign sign, chart)
└── docs/
    ├── plans/                implementation plans (committed)
    └── *.md                  plugin-specific docs
```

Rules every plugin follows:

- Manifest `id` = repo suffix (`hello-world`, `forgejo`, `github`, `memory`);
  it prefixes MCP tool names in AInsel (`forgejo_…`).
- The UI never bundles React or the SDK — they are externals provided by the
  console (parent design).
- The backend never stores the user's credential; it uses the scoped
  credential the hub attaches to each forwarded request, and filters data by
  the caller's group context (parent design, "Group awareness").
- Configuration that is per-install and non-secret (forge base URL, mem0
  URL) comes from chart values → env. Secrets come from k8s Secrets the
  chart references.
- The chart's `Plugin` resource references the image **by digest**, so
  signing (phase 2) binds to what runs.
- Health: `GET /healthz`. Manifest served at `/ainsel-plugin.json`.

### 2. The hello-world (template content)

A complete, tiny plugin with id `hello-world` that touches every integration
point once:

- **Page** `/` "Hello" in its own nav entry: shows the current user and
  their groups (from SDK context), and the result of one backend call.
- **Slot** `agent.panel`: "Hello, <agent>" plus that agent's last
  invocation (fetched via the backend, which calls the hub).
- **Backend API** `GET /api/hello?agent=<name>`: calls the hub with the
  scoped credential (`invocations:read`), returns a small JSON.
- **MCP tool** `hello` (→ `hello-world_hello` in AInsel): returns a greeting
  and the caller identity.
- **Visibility test**: the copyable group-filtering test the parent design
  promises.
- **Chart** installable as-is into a dev AInsel.

**Undefined contract → left out, tracked as issue** (owner's decision).
Some integration points depend on AInsel decisions not made yet: the
scoped-credential format and how the hub forwards it (headers), how the
console shares React/SDK with plugin modules, the visibility lookup
endpoint, the group context shape. The template does **not** invent these.
Where a hello-world feature needs one, the template leaves that part out
and opens a GitHub issue in `ainsel-plugin-template` naming the missing
contract, the AInsel phase expected to define it, and what the
hello-world will add once it exists. What is defined today (manifest
schema, `/ainsel-plugin.json`, `Plugin` CR, slot ids, permission
vocabulary, MCP over streamable HTTP) is implemented fully.

*My call:* this hello-world is the same thing AInsel's phase 7 calls the
"fixture plugin" — the template repo becomes its home and AInsel's e2e test
uses the template's image; the phase-7 plan should be adjusted to point here
rather than build a second one.

### 3. Template documentation

In the template repo `docs/` (and linked from AInsel's
`writing-a-plugin.md`, which stays the authoritative author guide in AInsel):

- `getting-started.md`: copy the template, rename (id, module path, chart),
  run against a dev AInsel, see hello-world appear.
- `structure.md`: the layout above and what goes where.
- `manifest.md`, `ui.md` (pages, slots, SDK context, native look),
  `backend.md` (scoped credential, calling the hub, group filtering),
  `mcp.md` (tools, naming), `packaging.md` (chart, `Plugin` CR, digest),
  `release.md` (signing), `checklist.md`.

Docs reference the AInsel reference pages (manifest schema, slot catalogue,
permission vocabulary) instead of duplicating them where possible.

### 4. Forge plugins (Forgejo, GitHub)

Two repos, same shape and same features; they differ in the forge adapter
(webhook headers/payload names, link format, auth model, MCP server).

#### 4a. Work view

Only work AInsel touched. Derived from AInsel's own records — **no plugin
database in v1** (*my call*): invocations + their events + tasklogs/token
metrics, read through the hub with the scoped credential.

- **Page "Now"**: runs currently pending/running whose connector belongs to
  this plugin's setup — agent, role, repo, issue/PR #, title, started, and
  a link ↗ to the issue/PR on the forge.
- **Page "Work"**: repo → issue → PRs → runs. Per issue/PR: runs (status,
  duration, agent/role), total time, total cost, last activity. PRs nest
  under the issue they reference (`#N` in title / branch `*/N-*` / "closes
  #N"); PRs that reference nothing stand alone. Filters: repo, agent, time
  range. Every issue/PR/repo has a link ↗ to the forge.
- **Slots**:
  - `invocation.panel`: "Worked on `owner/repo` #N — title ↗" with sibling
    runs on the same issue/PR and their total cost.
  - `agent.panel`: the issues/PRs this agent recently touched, with links.
- **Links** are built from the forge base URL configured for the install
  (`<base>/<owner>/<repo>/issues/<n>` / `/pulls/<n>`; GitHub
  `/<owner>/<repo>/issues|pull/<n>`, which redirects correctly for either).
- **MCP tools**: `list_work` (issues/PRs agents touched, with cost/time),
  `get_work_item` (one issue/PR: runs, cost, link). Read-only.

Which runs belong to the plugin: runs whose `connector` is one the plugin
manages (created or adopted by the wizard; recorded as the plugin's
configuration, see 4b).

#### 4b. Quick setup wizard

A plugin page "Setup", admin-only. One run of the wizard sets up one
**forge install** (a Forgejo org/instance, or a GitHub App set on
github.com or one GHES host).

Steps, each offering **create new** or **use existing**:

1. **Forge**: base URL (Forgejo URL; GitHub: github.com or GHES host).
2. **Identities** (entered, not created):
   - Forgejo: bot user logins + tokens for refiner/developer/reviewer.
   - GitHub: per role the App ID, installation id, private key, bot login
     (`<app>[bot]`).
   - Allowed human senders (e.g. the owner) for the trigger allow-lists.
3. **Personas**: default refiner/developer/reviewer personas shipped with
   the plugin, editable afterwards — or pick existing.
4. **Agents**: create the three agents (image, model chosen from existing
   agent images) — or pick existing.
5. **Connector(s)**: Forgejo one per org; GitHub one per App (mirrors the
   working dev setup) — or pick existing.
   The hub generates each new connector's webhook secret; the wizard shows
   it once together with the webhook URL.
6. **Forge tools for the agents**: attach the forge MCP + skill to the
   agents (see 4c for GitHub; Forgejo: register/adopt the forge MCP server
   with the bots' tokens).
7. **Triggers**: generated from the role pattern above with the entered
   bot logins/allow-lists filled in; shown for review before creation.
   Existing triggers on adopted connectors are left alone.
8. **Done**: per connector the webhook URL + generated secret to paste into
   the forge, and a checklist of the hand-made forge steps.

Setup is admin-only. *My call:* the page is listed for everyone (the
manifest has no per-page visibility yet) but non-admins see an
"admins only" note and the backend rejects non-admin setup calls. A
manifest visibility field is a later AInsel addition.

The wizard remembers the install (forge URL, managed connector/agent ids)
so the work view knows its runs and a second run for another org can reuse
the agents. Where that is stored is left to the builder (see below).

#### 4c. GitHub specifics

- Exactly one target per plugin install: github.com **or** one GHES host.
  The GHES API base is `<host>/api/v3`.
- Agents act as GitHub Apps. **The plugin provides its own GitHub MCP
  server** (owner's decision), replacing today's skill + env approach:
  - It holds each role's App credentials (from the wizard) and mints and
    refreshes installation tokens itself; agents never see the private
    key.
  - It identifies the calling agent from the hub-forwarded agent
    credential and acts as that agent's App (agent → role → App mapping
    from the install).
  - Tools cover what refiner/developer/reviewer do today: read/comment/
    label issues, create/read/update PRs, PR reviews and review comments,
    read repo contents. *My call:* plus a tool returning a short-lived
    installation token for `git` push/clone, since the developer pushes
    branches.
  - Works for github.com and GHES (API base from the install).
  - It also ships a **skill** describing how agents use these tools; the
    wizard attaches MCP + skill to the agents.
- *My call:* Forgejo keeps using a forgejo MCP server (register or adopt
  the existing `forgejo-mcp-server`), because PAT auth works there. The
  Forgejo plugin still ships a skill. Building an own Forgejo MCP is a
  later option if uniformity demands it.

Which runs belong to the plugin for older history: *my call* — runs on
adopted connectors before the install count too; where the event is gone
from retention, the row shows repo + number from tasklogs with a working
forge link and "title unknown".

### 5. Memory plugin

A simple look into mem0, and **the agents' way to use mem0** (owner's
decision): the plugin provides its own MCP server and a skill, and calls
the mem0 API itself.

- **Agent-facing MCP** (via the hub proxy, agent credential): `add_memory`,
  `search_memories`, `list_memories`. The plugin scopes every call to the
  calling agent (`user_id` = agent name, derived from the credential — the
  agent cannot pick another agent's memory). It **records each call**
  (agent, invocation if known, tool, query/content summary, result count,
  time), which is what the run and agent views show — no transcript
  parsing needed. *My call:* a small store for that log is required (see
  AInsel-side addition 3); falling back to transcript tool calls for runs
  before the plugin.
- **Skill** shipped with the plugin: when and how to search/store memory;
  the setup attaches MCP + skill to chosen agents, replacing the direct
  `mem0` registry entry for them.
- Target: the self-hosted mem0 REST server (*my call*, matches the dev
  instance); mem0 Cloud is out of scope for v1.
- The console side stays read-only (no editing/deleting memories in v1).

- **Page "Memories"**: browse and search memories per agent (agent picker,
  text search), showing content, created/updated, and source run if known.
- **Slots**:
  - `invocation.panel`: the run's memory activity — mem0 tool calls taken
    from the run transcript (what it searched for, what came back, what it
    stored).
  - `agent.panel`: memory count, recent memories, last memory use; marks
    agents that never touch memory.
  - `persona.panel`: memory usage of the agents using this persona, next to
    the instructions being edited.
- **MCP tools for operators** (users through AInsel's MCP): read-only
  `search_agent_memories`, `list_agent_memories`, `get_memory_activity`.
- Config: mem0 base URL (+ key secret if any) via chart values.
- Visibility: memories of agents the caller can read (parent design).

### 6. Deliverables of this round

Per repo, one initial commit on `main`:

- **Template**: full skeleton + hello-world + `docs/` + CI, plus one
  GitHub issue per left-out integration point (§2). Verified now: Go
  builds/tests, chart lints, manifest validates. *My call:* AInsel isn't
  published, so CI validates the manifest against a JSON schema copied
  from `shared/api/plugin`, swapped for the real package once AInsel is
  pushed. End-to-end waits for AInsel phases 4–6.
- **Forgejo / GitHub / Memory**: `README.md` (purpose, scope, status) and
  `docs/plans/2026-10-22-<name>-plugin.md` — an implementation plan that
  starts from "copy the template" and builds the features above in tasks.

## Constraints

- Plugin repos live on GitHub under `ainsel-project`; pushing their initial
  commits is part of this work (owner asked for it). The AInsel repo itself
  stays local per the parent design.
- The plugins depend on AInsel plugin-system phases 2–6 that are not
  built. Plans target the parent design's contract and must call out every
  AInsel-side addition they need.
- Conventional Commits; one topic per PR afterwards.

## AInsel-side additions the plugins need

*My call:* this round only **lists** these; AInsel's phase plans are
updated separately. Not built in the plugin repos:

1. **Permission vocabulary** — forge wizard needs write access beyond today's
   list: `connectors:read|write`, `triggers:read|write`,
   `mcp-servers:read|write`, `agent-images:read` (present). Work view needs
   `invocations:read`, `observability:read` (present). Memory needs
   `agents:read`, `personas:read`, `invocations:read`.
2. **Hub query** for "invocations with their event subject" (repo, issue/PR
   number, title, sender, event type) filterable by connector and
   repo/number, or equivalent — today the subject lives in the event store
   (retention-limited) and tasklogs. The plan for AInsel decides the shape.
3. **Plugin-owned state — not an AInsel addition.** Decided: each plugin
   keeps its own state (forge installs, memory call log, GitHub App keys)
   in storage its own chart provides (PVC with SQLite, and a Secret the
   chart's ServiceAccount may read/write). AInsel provides no plugin
   storage.
4. **Secrets** — webhook secrets are hub-generated (fine). Forgejo bot
   tokens must reach the forgejo MCP registration; GitHub App keys stay
   inside the GitHub plugin (its own Secret). The plugin needs a way to
   persist secrets it receives in the wizard — part of addition 3.
5. **Skills via plugin** — forge and memory plugins ship skills and attach
   them (and their MCP) to agents: needs `skills:write`, `agents:write`,
   `agent-images:write` (or wherever MCP/skill attachment lives).
6. **Agent identity on plugin MCP calls** — GitHub and memory MCP must know
   the calling agent (and ideally the invocation id) from the hub-forwarded
   credential (parent design phase 6 "agent ∩ grants").
7. **Page visibility** in the manifest (admin-only pages) — later.

## Left to the builder

- SDK consumption before npm publishing (git dependency, tarball, or local
  workspace link) — must work in CI.
- Exact hub endpoints used, given the AInsel phases as built.
- Visual design of pages, within console primitives.
- Default persona texts (start from the dev instance's personas).
- How the wizard persists installs (see addition 3).
- Exact MCP tool names, following AInsel's naming.
- Task breakdown inside each plan.
