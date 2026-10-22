# AInsel Plugin Template Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The template repo holds a working `hello-world` plugin that exercises every integration point whose AInsel contract is defined today, documentation for plugin authors, CI and a signed release, and one GitHub issue per integration point that is not defined yet.

**Architecture:** One container, one Go binary. It embeds `ainsel-plugin.json` and the built UI bundle and serves the manifest, `/healthz`, the UI assets under `/ui/`, a backend API under `/api/` and an MCP endpoint at `/mcp`. The UI is a Vite library build (an ES module) with React and the SDK left external. A Helm chart deploys the Deployment, Service, NetworkPolicy and the `Plugin` resource, which pins the image by digest.

**Tech Stack:** Go 1.26, `github.com/mark3labs/mcp-go` v1.2.1, React 19, TypeScript 6, Vite 8, Vitest 5, pnpm 9, Node 24, Helm 3, GitHub Actions, cosign (keyless).

**Spec:** `docs/design/2026-10-22-first-plugins-design.md` (§1–§3, §6), built on `docs/design/2026-10-22-plugin-system-design.md`.

**Before starting:** this plan was written before AInsel's plugin system (phases 1–7) existed. Re-read the AInsel code as it then stands (`shared/api/plugin`, the `Plugin` CRD, the hub proxy, `@ainsel/plugin-sdk`) and the open issues labelled `blocked-on-ainsel` in this repo; where AInsel now defines a contract that this plan leaves out, implement it instead of leaving it out, and close the issue.

## Global Constraints

- Module path `github.com/ainsel-project/ainsel-plugin-template`; plugin id `hello-world`; image `ghcr.io/ainsel-project/ainsel-plugin-template`.
- Manifest served at `GET /ainsel-plugin.json`, `pluginApi` `"1.0"`, max 256 KiB, unknown fields rejected (AInsel `shared/api/plugin`).
- Permission vocabulary (closed): `agent-images:read`, `agents:read`, `agents:write`, `invocations:read`, `observability:read`, `personas:read`, `personas:write`, `skills:read`, `skills:write`. Slots (closed): `observability.section`, `invocation.panel`, `agent.panel`, `persona.panel`.
- `Plugin` CR: `apiVersion: ainsel.dev/v1alpha1`, `kind: Plugin`, `metadata.name` == manifest `id`, `spec.service{name,port}`, `spec.image{repository,digest}`, optional `spec.displayName`, `spec.disabled`, `spec.approvedPermissions`, `spec.groupAccess`.
- The UI bundle must not include React, React DOM, `react/jsx-runtime` or `@ainsel/plugin-sdk` (they stay external).
- **Undefined contract → leave it out and open an issue** (spec §2). Do not invent: the scoped-credential format, forwarded headers, how React/SDK reach the plugin, the visibility lookup, the group context, or the page→component mapping.
- Conventional Commits, imperative, lowercase. End each commit with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **Manifest drift:** someone edits `ainsel-plugin.json` into something AInsel rejects (unknown field, bad id, a slot outside the list). Expected: `go test ./...` fails. Pinned in Task 1.
2. **React bundled by accident:** a dependency pulls React into `dist/index.js`, giving two Reacts in the console. Expected: the UI test fails. Pinned in Task 4.
3. **Chart without digest:** `helm template` with no `image.digest` must fail loudly instead of rendering a `Plugin` with an empty digest. Pinned in Task 5.
4. **Unknown paths:** `/ui/../ainsel-plugin.json`, `/ui/missing.js` and `/nope` return 404 without panicking. Pinned in Task 2.
5. **MCP over plain HTTP POST:** a streamable-HTTP `tools/list` without session headers lists `hello`. Pinned in Task 3.

---

### Task 1: Repo skeleton, manifest and manifest validation

**Files:**
- Create: `go.mod`, `.gitignore`, `.editorconfig`, `LICENSE` (Apache-2.0, matching AInsel), `Makefile`
- Create: `ainsel-plugin.json`
- Create: `assets.go` (package `plugintemplate`, at the repo root, so `//go:embed` reaches the root files)
- Create: `internal/manifest/manifest.go`: a verbatim copy of AInsel `shared/api/plugin/manifest.go` from AInsel `main` (after plugin-system phase 1 is merged), package renamed to `manifest`, with a header comment naming the source and commit. If AInsel's Go module is already importable, import it instead and skip the copy
- Create: `internal/manifest/manifest_test.go`
- Create: `ui/dist/.gitkeep`

**Interfaces:**
- Produces:
  ```go
  // assets.go
  //go:embed ainsel-plugin.json
  var ManifestJSON []byte
  //go:embed all:ui/dist
  var uiDist embed.FS
  func UI() fs.FS               // fs.Sub(uiDist, "ui/dist")
  // internal/manifest (copied API, unchanged): Parse, Manifest, Validate, Compatible, HostAPIVersion, ManifestPath, Permissions, Slots
  ```
- Manifest content (exact):
  ```json
  {
    "id": "hello-world",
    "displayName": "Hello World",
    "version": "0.1.0",
    "description": "Example plugin: one page, one slot, one API route, one MCP tool.",
    "pluginApi": "1.0",
    "ui": {
      "entry": "/ui/index.js",
      "pages": [{ "path": "/", "label": "Hello", "section": "Plugins", "icon": "hand" }],
      "slots": { "agent.panel": "HelloAgentPanel" }
    },
    "api": { "basePath": "/api" },
    "mcp": { "path": "/mcp" },
    "permissions": ["invocations:read"]
  }
  ```

- [ ] **Step 1: Write the failing test** `TestShippedManifestIsValid` in `internal/manifest/manifest_test.go`: `Parse(plugintemplate.ManifestJSON)` returns no error; `m.ID == "hello-world"`; `Compatible(m.PluginAPI, HostAPIVersion)` is true; `m.UI.Slots["agent.panel"] == "HelloAgentPanel"`. Add `TestRejectsUnknownField`: parsing the shipped manifest with `"extra":1` added returns an error containing `unknown field`.
- [ ] **Step 2: Run** `go test ./...`. Expected: FAIL (no package yet).
- [ ] **Step 3: Implement** `go.mod` (`go 1.26`), `assets.go`, the copied `internal/manifest`, the manifest, `ui/dist/.gitkeep`, `.gitignore` (`ui/node_modules`, `ui/dist/*` except `.gitkeep`, `/bin`). Makefile targets: `test` (`go test ./...` + `pnpm -C ui test`), `ui` (`pnpm -C ui install --frozen-lockfile && pnpm -C ui build`), `build` (depends on `ui`; `go build -o bin/plugin ./cmd/plugin`), `image` (`docker build -t $(IMAGE):dev .`), `chart-lint`, `run` (`go run ./cmd/plugin`).
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `chore: scaffold the plugin template with its manifest`

### Task 2: HTTP server: manifest, health, UI assets, hello API

**Files:**
- Create: `internal/server/server.go`, `internal/server/server_test.go`
- Create: `internal/api/hello.go`, `internal/api/hello_test.go`
- Create: `cmd/plugin/main.go`

**Interfaces:**
- Consumes: `plugintemplate.ManifestJSON`, `plugintemplate.UI()`, `manifest.Parse`
- Produces:
  ```go
  // internal/api
  type HelloResponse struct { Message string `json:"message"`; Version string `json:"version"` }
  func Hello(version string) http.HandlerFunc   // GET only; ?agent=<name> → "Hello, <name>!", else "Hello from hello-world!"
  // internal/server
  type Config struct { ManifestJSON []byte; UI fs.FS; MCP http.Handler; Version string }
  func New(cfg Config) http.Handler
  ```
  Routes: `GET /ainsel-plugin.json` (`application/json`, the bytes as-is), `GET /healthz` (`200 ok`), `GET /ui/` (`http.FileServerFS` on `cfg.UI`, prefix stripped), `GET /api/hello`, `/mcp` → `cfg.MCP` (Task 3 fills it; `nil` → 404). Everything else returns 404.
- `cmd/plugin/main.go`: parses the embedded manifest once (exits non-zero if invalid), takes `Version` from it, listens on `:$PORT` (default `8080`), and shuts down gracefully on SIGTERM.

- [ ] **Step 1: Write failing tests**: `TestHello` (with `agent=builder` → `"Hello, builder!"`, without it → `"Hello from hello-world!"`, `POST` → 405); `TestServerRoutes`, table-driven over `httptest`: manifest body equals `ManifestJSON` with JSON content type; `/healthz` 200; `/ui/index.js` served from a `fstest.MapFS`; `/ui/missing.js` 404; `/ui/../ainsel-plugin.json` 404 or a redirect that never serves the manifest; `/nope` 404; `/mcp` 404 when `MCP` is nil.
- [ ] **Step 2: Run** `go test ./internal/...`. Expected: FAIL.
- [ ] **Step 3: Implement** `Hello`, `New` (Go 1.22+ `http.ServeMux` patterns) and `main`.
- [ ] **Step 4: Run** `go test ./... && go build ./cmd/plugin`. Expected: PASS.
- [ ] **Step 5: Commit** `feat: serve manifest, ui assets and the hello api`

### Task 3: MCP endpoint with the `hello` tool

**Files:**
- Create: `internal/mcp/server.go`, `internal/mcp/server_test.go`
- Modify: `cmd/plugin/main.go` (pass `mcp.NewHandler(version)` as `Config.MCP`)

**Interfaces:**
- Produces: `func NewHandler(version string) http.Handler`. mcp-go `server.NewMCPServer("hello-world", version)` plus `server.NewStreamableHTTPServer(..., server.WithStateLess(true))`. One tool, `hello`: optional string arg `name`, result text `"Hello, <name>!"` or `"Hello from hello-world!"`. The description says AInsel exposes it as `hello-world_hello`.

- [ ] **Step 1: Write the failing test** `TestHelloTool`: through `httptest`, POST JSON-RPC `initialize`, then `tools/list` (contains `hello`), then `tools/call` `{name:"hello",arguments:{name:"ops"}}`, whose result text is `"Hello, ops!"`.
- [ ] **Step 2: Run** `go test ./internal/mcp/`. Expected: FAIL.
- [ ] **Step 3: Implement** `NewHandler` and wire it in `main`.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat: add the hello mcp tool`

### Task 4: UI bundle: page and agent slot

**Files:**
- Create: `ui/package.json` (`"packageManager": "pnpm@9.15.9"`, `"type": "module"`; `react`, `react-dom` ^19.3.0 as `peerDependencies` and `devDependencies`; dev: `vite` ^8.3.4, `@vitejs/plugin-react`, `typescript` ^6.0.3, `vitest` ^5.0.3, `@testing-library/react`, `jsdom`), `ui/pnpm-lock.yaml`, `ui/tsconfig.json`, `ui/vite.config.ts`
- Create: `ui/src/index.tsx`, `ui/src/api.ts`, `ui/src/HelloPage.tsx`, `ui/src/HelloAgentPanel.tsx`
- Test: `ui/src/HelloAgentPanel.test.tsx`, `ui/src/bundle.test.ts`

**Interfaces:**
- Produces (exports of `ui/src/index.tsx`): `HelloPage(): JSX.Element`, `HelloAgentPanel(props: { agentName: string }): JSX.Element` (props from the slot table in the parent design: `agent.panel` → agent name).
- `ui/src/api.ts`: `fetchHello(agent?: string): Promise<{ message: string; version: string }>` → `GET /plugins/hello-world/api/hello[?agent=]` (the hub proxy path from the parent design).
- `vite.config.ts`: library mode; entry `src/index.tsx`; `formats: ['es']`; `fileName: () => 'index.js'`; `rollupOptions.external: ['react', 'react-dom', 'react/jsx-runtime', '@ainsel/plugin-sdk']`; `outDir: 'dist'`, `emptyOutDir: true`. Keep `dist/.gitkeep` by recreating it in a `postbuild` script.
- Plain markup only: no SDK and no console primitives (issue: SDK not available, see Task 7). Loading and error states are plain text.

- [ ] **Step 1: Write failing tests**: `HelloAgentPanel` with `agentName="builder"` and a mocked `fetch` resolving `{message:"Hello, builder!",version:"0.1.0"}` renders `Hello, builder!`; a rejected fetch renders the text `Could not reach hello-world`. `bundle.test.ts` (runs after build): `dist/index.js` exists, exports `HelloPage` and `HelloAgentPanel`, and contains neither `react.production` nor `__SECRET_INTERNALS`, nor any of the React package source markers.
- [ ] **Step 2: Run** `pnpm -C ui install && pnpm -C ui test`. Expected: FAIL.
- [ ] **Step 3: Implement** components, `api.ts`, the Vite config, and the scripts `build`, `test` (`vitest run`; `bundle.test.ts` runs `vite build` in `beforeAll`).
- [ ] **Step 4: Run** `make ui && pnpm -C ui test && go build ./cmd/plugin`. Expected: PASS, binary embeds `ui/dist/index.js`.
- [ ] **Step 5: Commit** `feat: add the hello page and agent panel ui`

### Task 5: Container image and Helm chart

**Files:**
- Create: `Dockerfile`, `.dockerignore`
- Create: `chart/Chart.yaml` (name `hello-world`, version `0.1.0`, appVersion `0.1.0`), `chart/values.yaml`, `chart/templates/_helpers.tpl`, `deployment.yaml`, `service.yaml`, `networkpolicy.yaml`, `plugin.yaml`, `chart/tests/render_test.sh`

**Interfaces:**
- `Dockerfile`: stage `node:24-bookworm` runs `make ui`; stage `golang:1.26` runs `CGO_ENABLED=0 go build -o /plugin ./cmd/plugin`; final `gcr.io/distroless/static-debian12:nonroot`, `EXPOSE 8080`, `USER nonroot`.
- `values.yaml`:
  ```yaml
  image: { repository: ghcr.io/ainsel-project/ainsel-plugin-template, digest: "" }  # digest required
  service: { port: 8080 }
  plugin: { create: true, disabled: false, approvedPermissions: [] }
  networkPolicy: { enabled: true, hubPodSelector: { app.kubernetes.io/name: ainsel-hub-backend } }
  resources: { requests: { cpu: 10m, memory: 32Mi }, limits: { memory: 128Mi } }
  ```
- Deployment image is `{{repository}}@{{digest}}`; liveness and readiness use `/healthz`; labels include `ainsel.dev/plugin: hello-world`. `plugin.yaml` renders the CR with `metadata.name: hello-world` and `spec.image.digest: {{ required "image.digest is required" .Values.image.digest }}`. The NetworkPolicy allows ingress only from `hubPodSelector` on the service port.

- [ ] **Step 1: Write the failing test** `chart/tests/render_test.sh`: (a) `helm template t chart` without digest exits non-zero with `image.digest is required`; (b) with `--set image.digest=sha256:abc` the output contains `kind: Plugin`, `name: hello-world`, `digest: sha256:abc`, and the image `ghcr.io/ainsel-project/ainsel-plugin-template@sha256:abc`; (c) `helm lint chart --set image.digest=sha256:abc` passes.
- [ ] **Step 2: Run** `bash chart/tests/render_test.sh`. Expected: FAIL.
- [ ] **Step 3: Implement** the chart and Dockerfile; Makefile `chart-lint` runs the script.
- [ ] **Step 4: Run** `bash chart/tests/render_test.sh && docker build -t hello-world:dev . && docker run --rm -d -p 18080:8080 --name hw hello-world:dev && curl -fs localhost:18080/ainsel-plugin.json && curl -fs localhost:18080/ui/index.js >/dev/null; docker rm -f hw`. Expected: all succeed.
- [ ] **Step 5: Commit** `feat: package the plugin as an image and helm chart`

### Task 6: CI and signed release

**Files:**
- Create: `.github/workflows/ci.yml`, `.github/workflows/release.yml`

**Interfaces:**
- `ci.yml` (push to main, PRs): Go 1.26 `go vet ./... && go test ./...`; pnpm 9 / Node 24 `make ui && pnpm -C ui test`; `helm` + `bash chart/tests/render_test.sh`; `docker build`.
- `release.yml` (tag `v*`): permissions `contents: read`, `packages: write`, `id-token: write`. Build and push `ghcr.io/ainsel-project/ainsel-plugin-template:<tag>` with `docker/build-push-action`; capture the digest; `cosign sign --yes ghcr.io/...@<digest>` (keyless, GitHub OIDC); `helm package chart` and push to `oci://ghcr.io/ainsel-project/charts`; job summary prints the digest for `image.digest`.

- [ ] **Step 1: Validate** with `actionlint` (or `docker run --rm -v $PWD:/repo rhysd/actionlint -color` from the repo root). Expected: no findings.
- [ ] **Step 2: Commit** `ci: test, build and sign the plugin image`

### Task 7: Author documentation and open issues for undefined contracts

**Files:**
- Create: `README.md`, `docs/getting-started.md`, `docs/structure.md`, `docs/manifest.md`, `docs/ui.md`, `docs/backend.md`, `docs/mcp.md`, `docs/packaging.md`, `docs/release.md`, `docs/checklist.md`, `docs/open-contracts.md`

**Content requirements:**
- `README.md`: what the template is; the hello-world feature list; "copy this repo" quickstart; status line: *runs standalone today; inside AInsel once plugin-system phases 4–6 ship*; link to `docs/open-contracts.md`.
- `getting-started.md`: copy and rename. Covers the plugin id in the manifest, the module path, the chart name, the image, the UI API base path in `ui/src/api.ts` and the `metadata.name` in `plugin.yaml`, with a `grep -rn hello-world` check. Then `make test build run` and curl the manifest. Then deploy into a dev AInsel with `helm install … --set image.digest=…` and approve permissions via `approve_plugin_permissions`.
- `structure.md`: the tree from spec §1, one line per path.
- `manifest.md`: every field, the closed permission and slot lists (Global Constraints), and the rule that `id` prefixes MCP tool names.
- `ui.md`: exports, externals, the proxy path `/plugins/<id>/api`, and the slot props table from the parent design.
- `backend.md`, `mcp.md`, `packaging.md` (digest pinning, NetworkPolicy), `release.md` (tagging, cosign keyless, where the digest comes from), `checklist.md` (pre-release checks).
- `open-contracts.md`: a table of the undefined points below → issue link → AInsel phase.

**Issues** (already open in `ainsel-project/ainsel-plugin-template`, label `blocked-on-ainsel`). Each states the missing contract, the expected AInsel phase, and what the hello-world adds once it exists:
1. Scoped credential and forwarded request headers. Hello API and MCP tool to call the hub (`invocations:read`) and echo the caller (phase 3/4).
2. Sharing React and the SDK with plugin modules, plus SDK distribution outside the AInsel repo. UI to use `usePluginContext()` and console primitives (phase 5).
3. Page → component mapping in the manifest (`ui.pages[]` has no component field). `HelloPage` wiring (phase 5).
4. Group context and the visibility lookup. The copyable visibility test (phase 3).
5. Local development loop against a dev AInsel (no phase yet).
6. Trusted identities for keyless cosign signatures from GitHub Actions (phase 2).
7. Replace the vendored `internal/manifest` with the AInsel module once it is published.

- [ ] **Step 1: Write the docs.** Run `grep -rn "TODO\|TBD" docs README.md`. Expected: no hits.
- [ ] **Step 2: Commit** `docs: add plugin author documentation`
- [ ] **Step 3:** The 7 issues already exist in this repo (label `blocked-on-ainsel`). Link each from `docs/open-contracts.md`, and close the ones AInsel has resolved by now.

### Task 8: Verification

- [ ] Run `make test && make build && bash chart/tests/render_test.sh && docker build -t hello-world:dev .`. Expected: all pass.
- [ ] Run `git log --oneline` and check that every commit follows Conventional Commits.
