# AInsel Plugin Template

The starting point for AInsel plugins: copy this repo, rename a handful of
places, and you have a working plugin that integrates with AInsel the same way
every other plugin does — manifest, UI bundle, backend API, MCP endpoint, Helm
chart, signed release.

> **Status: runs standalone today, and appears in a running AInsel today.** The
> plugin serves its manifest, UI, API, MCP and health (`make run`); AInsel's hub
> proxy and console runtime are built, so a plugin installed with the chart
> shows its page, its slot and its caller in the console. What is not built is
> MCP tool aggregation (phase 6) — the endpoint and the tool exist, AInsel does
> not list them yet
> ([issue #9](https://github.com/ainsel-project/ainsel-plugin-template/issues/9)).
> The `Plugin` resource the chart installs is read by AInsel's reconciler.

## What a plugin is

A container in the AInsel namespace that serves a manifest
(`GET /ainsel-plugin.json`), a UI bundle the AInsel console loads at runtime,
an optional backend API and an optional MCP endpoint. AInsel's hub is the
front door for all of it: the browser and agents only ever talk to AInsel,
which proxies `/api/v1/plugins/<id>/ui/*`, `/api/v1/plugins/<id>/api/*` and
`/api/v1/plugins/<id>/mcp` to the plugin's pods. An admin registers the plugin
with a `Plugin` resource (`ainsel.dev/v1alpha1`) that pins the image by digest.

## Hello world

The template ships a complete, tiny plugin with id `hello-world` that touches
every integration point whose AInsel contract is defined today:

- **Manifest** `ainsel-plugin.json`, served verbatim at
  `GET /ainsel-plugin.json` and parsed + validated again at startup.
- **Page** `/` ("Hello", nav section "Plugins") rendered by the exported
  `HelloPage` component.
- **Slot** `agent.panel` filled by `HelloAgentPanel`, which greets the agent
  the slot hands it.
- **Backend API** `GET /api/hello?agent=<name>` returning
  `{ "message": …, "version": … }` — plus the caller the hub forwarded and that
  agent's last invocation, read from the hub with the request's own credential.
- **MCP tool** `hello` over streamable HTTP at `/mcp` (stateless); in AInsel it
  is qualified as `hello-world_hello` — the naming is defined, the tool list is
  phase 6 ([issue #9](https://github.com/ainsel-project/ainsel-plugin-template/issues/9)).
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
   curl -s localhost:8080/ainsel-plugin.json | jq '.id, .permissions'
   curl -s "localhost:8080/api/hello?agent=builder"
   ```

Then deploy the chart into a dev AInsel — see
[docs/getting-started.md](docs/getting-started.md).

## Layout

```
.
├── ainsel-plugin.json        the manifest (source of truth; embedded in the binary)
├── assets.go                 go:embed of the manifest and ui/dist
├── cmd/plugin/main.go        startup: parse manifest, serve, graceful shutdown
├── internal/
│   ├── server/               the one mux: /ainsel-plugin.json, /healthz, /ui/, /api/, /mcp
│   ├── api/                  backend API handlers (manifest api.basePath)
│   ├── hub/                  the forwarded caller, and the client that calls the hub back
│   ├── mcp/                  MCP endpoint (streamable HTTP, stateless)
│   └── manifest/             AInsel manifest parser (vendored — issue #7)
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
- [docs/ui.md](docs/ui.md) — exports, externals, the proxy path, slot props
- [docs/backend.md](docs/backend.md) — routes, the hub as front door
- [docs/mcp.md](docs/mcp.md) — tools, naming, the stateless endpoint
- [docs/packaging.md](docs/packaging.md) — chart, digest pinning, NetworkPolicy
- [docs/release.md](docs/release.md) — tagging, keyless signing, the digest
- [docs/checklist.md](docs/checklist.md) — what to pass before you tag
- [docs/open-contracts.md](docs/open-contracts.md) — what is intentionally
  missing, and the issue tracking each gap

Background:
[design: first plugins & template](docs/design/2026-10-22-first-plugins-design.md),
built on [design: AInsel plugin system](docs/design/2026-10-22-plugin-system-design.md),
and the [implementation plan](docs/plans/2026-10-22-plugin-template.md).

## Plugins built from this template

- [ainsel-plugin-forgejo](https://github.com/ainsel-project/ainsel-plugin-forgejo)
- [ainsel-plugin-github](https://github.com/ainsel-project/ainsel-plugin-github)
- [ainsel-plugin-memory](https://github.com/ainsel-project/ainsel-plugin-memory)
