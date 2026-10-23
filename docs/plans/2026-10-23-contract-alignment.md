# Contract Alignment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Bring the hello-world template in line with the AInsel plugin contract as implemented in AInsel plugin-system phases 1–5, so the template installs, becomes Ready and renders inside a real AInsel.

**Architecture:** Same shape as today (one Go binary serving manifest, UI bundle, API and MCP; Helm chart with Plugin CR). Changes: re-vendored manifest package (API 1.1), the hub proxy prefix `/api/v1/plugins/<id>/…`, chart labels and NetworkPolicy peers AInsel requires, and a small `internal/hub` package that reads the forwarded caller and calls the hub with the scoped credential.

**Tech Stack:** Go 1.26, mcp-go v1.2.1, React 19, Vite 8, vitest, Helm.

**Spec:** AInsel `docs/superpowers/specs/2026-10-22-plugin-system-design.md` (copied at `docs/design/`) plus the implemented contract on AInsel branch `feat/plugin-system` (commit 269400d). Where code and design differ, the code wins — it is what the plugin talks to.

## Global Constraints

- The template rule stands: anything AInsel has not defined is left out and tracked as an issue, never invented.
- Hub proxy mount: `/api/v1/plugins/<id>/{ui,api,mcp}/<rest>`; the hub strips `Authorization`, `Cookie`, `X-Ainsel-*`, `X-Forwarded-*` and adds `X-Ainsel-Plugin-Id`, `X-Ainsel-Forwarded-Prefix`, and (api/mcp, authenticated user only) `X-Ainsel-Credential: ainselp_<jwt>` and `X-Ainsel-Context: <base64url, no padding, JSON>`.
- `X-Ainsel-Context` JSON: `{"pluginId","kind","sub","username","isAdmin","permissions":[],"groups":[{"id","name","role"}],"invocationId"}`.
- Calling the hub: `Authorization: Bearer <the X-Ainsel-Credential value>`; hub base URL from env `HUB_URL`, chart value `hub.url`, default `http://hub-backend:8080` (AInsel's hub Service and port; plugins live in AInsel's namespace). Empty `HUB_URL` = hub calls disabled.
- Plugin pods carry label `ainsel.io/plugin: "true"`; ingress must admit pods labelled `app.kubernetes.io/component: hub-backend` and `app.kubernetes.io/component: k8s-event-source-gateway-operator`.
- Console import map specifiers (all external in the Vite build): `react`, `react-dom`, `react-dom/client`, `react/jsx-runtime`, `@ainsel/plugin-sdk`.
- `@ainsel/plugin-sdk` is not distributable yet (issue #2) — the UI keeps plain `fetch`, no SDK import.
- Phase-6 manifest fields (`skills`, `mcp.audience`) are not committed in AInsel yet — not vendored, not used.

## Review Focus

- Standalone run (no hub, no headers): every route still answers; `/api/hello` has no `caller` and no `lastInvocation`.
- Malformed `X-Ainsel-Context` (bad base64, bad JSON): treated as no caller, never a 500, never a panic.
- Hub answers 403 for the last-invocation lookup (caller cannot read that agent): `lastInvocation` omitted, request still 200.
- Hub unreachable or 5xx: `/api/hello` answers 502 `{"error":"hub unavailable"}`; credential never logged.
- Strict manifest decode: the shipped `ainsel-plugin.json` with `component` parses under the vendored package and passes `CheckManifestRoutes`.

---

### Task 1: Re-vendor the manifest package, manifest 1.1

**Files:**
- Replace: `internal/manifest/manifest.go`, `internal/manifest/manifest_test.go` with AInsel `shared/api/plugin/manifest.go` / `manifest_test.go` from commit 269400d (`git -C <ainsel> show 269400d:shared/api/plugin/manifest.go`), package renamed `plugin` → `manifest`, vendoring header updated to name branch `feat/plugin-system`, commit 269400d, issue #7.
- Modify: `ainsel-plugin.json` — `"pluginApi": "1.1"`, page gets `"component": "HelloPage"`.
- Modify: `internal/server/manifest_routes_test.go` and any test using `PluginAPI: "1.0"` → `"1.1"`.
- Modify: `assets_test.go` / server tests only if they assert on the changed fields.

**Interfaces:** Produces `manifest.Page{Path, Label, Section, Icon, Component, Visibility}`, `manifest.HostAPIVersion == "1.1"`, the 16-permission `manifest.Permissions`.

- [ ] Step 1: Copy both files, rename the package, keep the vendoring header.
- [ ] Step 2: Add a test in `internal/server` (or the existing embedded-manifest test) asserting the shipped manifest parses, is `Compatible`, and its `/` page has `Component == "HelloPage"`.
- [ ] Step 3: Update the manifest JSON and stale `1.0` test fixtures.
- [ ] Step 4: `go test ./...` and `go vet ./...` pass.
- [ ] Step 5: Commit `feat: vendor manifest API 1.1 and name the page component`.

### Task 2: Chart labels, NetworkPolicy peers, groupAccess

**Files:** `chart/templates/_helpers.tpl`, `chart/templates/deployment.yaml`, `chart/templates/networkpolicy.yaml`, `chart/templates/plugin.yaml`, `chart/values.yaml`, `chart/tests/render_test.sh`.

- [ ] Step 1: Pod template labels (not `selectorLabels`) gain `ainsel.io/plugin: "true"`.
- [ ] Step 2: Replace `networkPolicy.hubPodSelector` with `networkPolicy.allowFrom` — a list of `matchLabels` maps, default `[{app.kubernetes.io/component: hub-backend}, {app.kubernetes.io/component: k8s-event-source-gateway-operator}]`, each rendered as one `podSelector` peer on the service port.
- [ ] Step 3: `plugin.groupAccess: []` rendered as `spec.groupAccess` with `{{- with }}` like `approvedPermissions`.
- [ ] Step 4: New `hub.url` value (default `http://hub-backend:8080`) rendered as env `HUB_URL` on the container.
- [ ] Step 5: `render_test.sh`: use a 64-hex digest; assert the pod label, both NetworkPolicy peers, `HUB_URL`, and `groupAccess` present when set / absent when empty.
- [ ] Step 6: `bash chart/tests/render_test.sh` passes; commit `fix: label plugin pods and admit the hub and operator`.

### Task 3: `internal/hub` — caller context and hub client

**Files:** Create `internal/hub/caller.go`, `internal/hub/client.go`, tests beside them. Modify `internal/api/hello.go` (+ test), `internal/mcp/server.go` (+ test), `internal/server/server.go` (Config gains `Hub *hub.Client`), `cmd/plugin/main.go` (reads `HUB_URL`).

**Interfaces (produced):**
- `type Group struct{ ID, Name, Role string }` (json `id`,`name`,`role`)
- `type Caller struct{ PluginID, Kind, Sub, Username string; IsAdmin bool; Permissions []string; Groups []Group; InvocationID string }` (json names as in Global Constraints)
- `func CallerFromRequest(r *http.Request) (Caller, bool)` — decodes `X-Ainsel-Context`; false on absent or malformed.
- `func CredentialFromRequest(r *http.Request) string` — `X-Ainsel-Credential` or "".
- `type Client struct{ BaseURL string; HTTP *http.Client }`; `func NewClient(baseURL string) *Client` (nil when baseURL is ""; HTTP timeout 10s).
- `func (c *Client) GetJSON(ctx context.Context, credential, path string, query url.Values, out any) error` — sets `Authorization: Bearer <credential>`; non-2xx → `*StatusError{Code int}`.
- `type Invocation struct{ ID, AgentName, Status, StartTime string }` (json `id`,`agentName`,`status`,`startTime`); `func (c *Client) LastInvocation(ctx, credential, agent string) (*Invocation, error)` — `GET /api/v1/invocations?agent=<agent>&limit=1`, response `{"invocations":[…]}`, nil when empty.
- `GET /api/hello` response: `{"message","version","caller"?:{"username","groups":[…]},"lastInvocation"?:Invocation}`. `caller` only when context present; `lastInvocation` looked up only when `agent` set, a credential is present and the client is non-nil; hub 403/404 → omitted; other errors → 502 `{"error":"hub unavailable"}`. With a caller, `message` without agent is `"Hello, <username>!"`.
- MCP `hello` tool: greets the caller's username when the context header is present (via `WithHTTPContextFunc`), otherwise unchanged.

- [ ] Step 1: Tests first — caller decode (valid, absent, bad base64, bad JSON), client sets bearer + path + query against `httptest.Server`, StatusError on 403/500, LastInvocation empty list → nil; hello handler cases from Review Focus; MCP tool with and without context.
- [ ] Step 2: Implement; the credential never appears in logs or errors.
- [ ] Step 3: `go test ./... && go vet ./...` pass; commit `feat: read the forwarded caller and call the hub with the scoped credential`.

### Task 4: UI on the real proxy prefix

**Files:** `ui/src/api.ts`, `ui/src/useHello.ts`, `ui/src/HelloPage.tsx`, `ui/src/HelloAgentPanel.tsx`, `ui/src/index.tsx` (comments), tests, `ui/vite.config.ts`, `ui/src/bundle.test.ts`.

- [ ] Step 1: `fetchHello` calls `/api/v1/plugins/hello-world/api/hello`; `HelloResponse` gains optional `caller` and `lastInvocation` matching Task 3.
- [ ] Step 2: Page shows the greeting and, when present, the caller's groups; panel shows the greeting and, when present, the last invocation's status and start time; neither breaks when the fields are absent.
- [ ] Step 3: `react-dom/client` added to `external`; bundle test asserts none of the five specifiers is bundled.
- [ ] Step 4: Update comments that cite issues #1/#3/#4 or the old prefix.
- [ ] Step 5: `pnpm -C ui test && pnpm -C ui build` pass; commit `fix: call the plugin api through the hub's /api/v1 mount`.

### Task 5: Docs

**Files:** `README.md`, `docs/*.md` (not `docs/design`, not `docs/plans`).

- [ ] Step 1: Every `/plugins/<id>` → `/api/v1/plugins/<id>`; manifest page lists API 1.1, `component`, `visibility`, the 16 permissions, the id regex `^[a-z][a-z0-9-]{0,29}[a-z0-9]$`, the path rules, 256 KiB cap, strict decode.
- [ ] Step 2: `docs/backend.md`: forwarded/stripped headers, caller context, the credential (5-minute `ainselp_` token, `Authorization: Bearer`), the route→permission table summary, `HUB_URL`, the background credential (`POST /api/internal/plugins/<id>/credentials`, answers only verified pod IPs, `groupAccess` scoped) and `POST /api/v1/plugin-context/visible` for background work.
- [ ] Step 3: `docs/ui.md`: import map specifiers, exact slot props (`observability.section {range}`, `invocation.panel {invocationId, agentName}`, `agent.panel {agentName}`, `persona.panel {personaId}`), page props none, `/p/<id>` routes, error boundary; SDK API listed as "available in the console, not yet installable — #2".
- [ ] Step 4: `docs/packaging.md` / `docs/release.md` / `docs/getting-started.md`: pod label, NetworkPolicy peers, `groupAccess`, `hub.url`; keyless trust via AInsel values `plugins.signing.keyless: [{issuer: https://token.actions.githubusercontent.com, subjectRegExp: ^https://github.com/<org>/<repo>/\.github/workflows/release\.yml@refs/tags/v.*$}]` instead of turning signing off.
- [ ] Step 5: `docs/open-contracts.md`: rows #1, #3, #4, #6 resolved (move to a "Resolved" list with what landed); #2 narrowed to SDK distribution; #5, #7 stay; add rows for phase-6 MCP aggregation/tool audience/plugin skills (new issue) — link it.
- [ ] Step 6: Commit `docs: describe the contract AInsel implements`.
