# AInsel Plugin Template

The starting point for AInsel plugins: copy this repo, rename a handful of
places, and you have a working plugin that integrates with AInsel the same way
every other plugin does — manifest, UI bundle, backend API, MCP endpoint, Helm
chart, signed release.

> **Status: runs standalone today, and speaks AInsel's current contract.** The
> plugin serves its manifest, UI, API, MCP endpoint, skill and health with
> `make run`; AInsel's hub proxy and console runtime are built, so a plugin
> installed with the chart shows its page, its slot and its caller in the
> console, and its tool is listed and called by the hub. Every shape here is
> AInsel's own rather than invented: this template is verified against AInsel
> `cc0738c`, whose
> [plugin reference](https://github.com/ainsel-project/ainsel/blob/main/docs/plugin-reference.md)
> is the lookup table and whose
> [author guide](https://github.com/ainsel-project/ainsel/blob/main/docs/writing-a-plugin.md)
> is the walkthrough. The UI is built on the console's own SDK —
> `@ainsel/plugin-sdk` from npm — so the page renders console primitives and
> calls its backend through the SDK's client rather than guessing the path.
> The manifest parser is AInsel's own: the template imports
> `shared/api/plugin` from AInsel's Go module, so the template and the hub
> validate a manifest with the same code — nothing vendored can drift.
> The open gaps are listed in
> [docs/open-contracts.md](docs/open-contracts.md). The `Plugin` resource the
> chart installs is read by AInsel's reconciler.

## What a plugin is

A container in the AInsel namespace that serves a manifest
(`GET /ainsel-plugin.json`), a UI bundle the AInsel console loads at runtime,
an optional backend API, an optional MCP endpoint and optional skill documents.
AInsel's hub is the front door for all of it: the browser and agents only ever
talk to AInsel, which proxies `/api/v1/plugins/<id>/ui/*`,
`/api/v1/plugins/<id>/api/*` and `/api/v1/plugins/<id>/mcp` to the plugin's
pods, lists the plugin's tools for its own MCP server and for agent runtimes,
and fetches the skill documents the manifest declares. An admin registers the
plugin with a `Plugin` resource (`ainsel.dev/v1alpha1`) that pins the image by
digest.

## Hello world

The template ships a complete, tiny plugin with id `hello-world` that touches
every integration point whose AInsel contract is defined today:

- **Manifest** `ainsel-plugin.json`, served verbatim at
  `GET /ainsel-plugin.json` and parsed + validated again at startup.
- **Page** `/` ("Hello", nav section "Plugins") rendered by the exported
  `HelloPage` component.
- **Slot** `agent.panel` filled by `HelloAgentPanel`, which greets the agent the
  slot hands it — by id (`metadata.name`), the value the hub looks agents up by.
- **Backend API** `GET /api/hello?agent=<id>` returning
  `{ "message": …, "version": … }` — plus the caller the hub forwarded and that
  agent's last invocation, read from the hub with the request's own credential.
  Without that credential it answers `401 {"error":"missing credential"}`
  instead of greeting as the plugin itself.
- **MCP tool** `hello` over streamable HTTP at `/mcp` (stateless), with
  `mcp.audience: { "hello": "both" }`. An operator reaches it as
  `hello_world_hello` through AInsel's MCP server; an agent reaches it as plain
  `hello` through the `plugin-hello-world` registry row the hub maintains
  ([docs/mcp.md](docs/mcp.md)).
- **Skill** `skills/hello/SKILL.md`, served at the path the manifest names so
  the hub can fetch it; the registry row comes back as `hello-world-hello`,
  tagged `plugin:hello-world` and read-only through the API.
- **Chart**: Deployment (image by digest, distroless, read-only root
  filesystem, the `ainsel.io/plugin` pod label AInsel selects plugin pods by),
  Service, NetworkPolicy (the hub and AInsel's operator are the only clients)
  and the `Plugin` resource.
- **Release**: tag `v*` → image to GHCR, cosign keyless signature, chart to
  GHCR — see [docs/release.md](docs/release.md).

Integration points whose AInsel contract is not defined yet are left out on
purpose — no invented formats. Each one is an open issue labelled
`blocked-on-ainsel`, listed with what it will add in
[docs/open-contracts.md](docs/open-contracts.md).

## Quickstart: copy this repo

1. Create your repo from this one, then work through the rename list in
   [docs/getting-started.md](docs/getting-started.md) (plugin id, Go module
   path, chart name, image, UI API base path).
2. Run it:

   ```bash
   make test    # Go + UI tests
   make build   # UI bundle + plugin binary (bin/plugin)
   make run     # serves on :8080 (PORT to change)
   ```

3. Check it answers:

   ```bash
   curl -s localhost:8080/ainsel-plugin.json | jq '.id, .mcp.audience, .skills'
   curl -s localhost:8080/skills/hello/SKILL.md | head -3
   curl -s -o /dev/null -w '%{http_code}\n' "localhost:8080/api/hello?agent=builder"   # 401
   ```

   That `401` is the plugin working: the API greets the caller the hub
   forwarded, and standalone there is no forwarded credential to greet with.

Then deploy it into a dev AInsel — the dev loop is
[docs/getting-started.md](docs/getting-started.md).

## Layout

```
.
├── ainsel-plugin.json        the manifest (source of truth; embedded in the binary)
├── assets.go                 go:embed of the manifest and ui/dist
├── cmd/plugin/main.go        startup: parse manifest, serve, graceful shutdown
├── internal/
│   ├── server/               the one mux: /ainsel-plugin.json, /healthz, /ui/, /skills/, /api/, /mcp
│   ├── api/                  backend API handlers (manifest api.basePath)
│   ├── settings/             the managed-agents settings store (role × field, dirty flag) — docs/managed-agents.md
│   ├── hub/                  the forwarded caller and invocation id, and the client that calls the hub back
│   └── mcp/                  MCP endpoint (streamable HTTP, stateless)
├── skills/hello/SKILL.md     the skill the manifest declares, fetched by the hub
├── ui/                       pnpm + Vite library build → dist/index.js (ES module)
│   └── src/                  index.tsx exports HelloPage + HelloAgentPanel
├── chart/                    Helm: Deployment, Service, NetworkPolicy, Plugin CR
├── Dockerfile                ui build → go build (UI embedded) → distroless
├── Makefile                  test, ui, build, image, chart-lint, run
├── .github/workflows/        ci.yml (gates) · release.yml (digest, cosign, chart)
└── docs/                     author docs (below) · design/ · plans/
```

## Docs

Start with [docs/getting-started.md](docs/getting-started.md), then:

- [docs/structure.md](docs/structure.md) — what lives where and why
- [docs/manifest.md](docs/manifest.md) — every field, the closed vocabularies
- [docs/ui.md](docs/ui.md) — exports, externals, the SDK, slot props
- [docs/backend.md](docs/backend.md) — routes, the hub as front door, the
  credential rule and the visibility lookup
- [docs/managed-agents.md](docs/managed-agents.md) — the pattern for plugins
  that run agents on the hub: created-only resources, plugin-owned per-role
  settings with a dirty-flag winner rule, triggered (never timed) reconcile
- [docs/mcp.md](docs/mcp.md) — tools, naming, the stateless endpoint
- [docs/packaging.md](docs/packaging.md) — chart, digest pinning, NetworkPolicy
- [docs/release.md](docs/release.md) — tagging, keyless signing, the digest
- [docs/checklist.md](docs/checklist.md) — what to pass before you tag
- [docs/open-contracts.md](docs/open-contracts.md) — what is intentionally
  missing, and the issue tracking each gap

The contract this template implements is AInsel's —
[plugin reference](https://github.com/ainsel-project/ainsel/blob/main/docs/plugin-reference.md)
for the fields and headers,
[writing a plugin](https://github.com/ainsel-project/ainsel/blob/main/docs/writing-a-plugin.md)
for the walkthrough; both verified against AInsel `main` at `cc0738c`. The
console's shared layout classes the example pages use (`stack`, `gap-sm`,
`text-*`) postdate that pin — they ship with AInsel **v0.4.0**
([ainsel#398](https://github.com/ainsel-project/ainsel/pull/398),
[#399](https://github.com/ainsel-project/ainsel/pull/399)), the minimum console
for the example pages; on an older console they render unstyled (see [docs/ui.md](docs/ui.md) §CSS).

Background:
[design: first plugins & template](docs/design/2026-10-22-first-plugins-design.md),
built on [design: AInsel plugin system](docs/design/2026-10-22-plugin-system-design.md),
and the [implementation plan](docs/plans/2026-10-22-plugin-template.md).

## Plugins built from this template

- [ainsel-plugin-forgejo](https://github.com/ainsel-project/ainsel-plugin-forgejo)
- [ainsel-plugin-github](https://github.com/ainsel-project/ainsel-plugin-github)
- [ainsel-plugin-memory](https://github.com/ainsel-project/ainsel-plugin-memory)
