# Phase 6 Alignment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Bring the template in line with AInsel PR #135 as it stands at `b20eba1` (plugin system phases 1–6 plus the author guide), so it shows tool audiences and a plugin-shipped skill, follows the guide's credential rule, and documents the dev loop AInsel now defines.

**Architecture:** Unchanged shape. Re-vendored manifest package gains `mcp.audience` and `skills`; the binary serves one skill document; the API refuses calls without a forwarded credential; the MCP server reads `X-Ainsel-Invocation-Id`.

**Tech Stack:** Go 1.26, mcp-go v1.2.1, React 19, Vite 8, Helm.

**Spec:** AInsel `docs/plugin-reference.md` and `docs/writing-a-plugin.md` at `b20eba1` (branch `feat/plugin-system`, PR #135). Where they and older template docs differ, AInsel wins.

## Global Constraints

- Vendor `shared/api/plugin/manifest.go` and `manifest_test.go` from AInsel `b20eba1`, package renamed `plugin` → `manifest`, vendoring header names branch `feat/plugin-system`, commit `b20eba1`, issue #7.
- Manifest gains `"mcp": { "path": "/mcp", "audience": { "hello": "both" } }` and `"skills": [ { "name": "hello", "description": "How agents use the hello-world plugin's hello tool", "path": "/skills/hello/SKILL.md" } ]`.
- Skill rules: name `^[a-z][a-z0-9-]{0,48}[a-z0-9]$`, at most 20 skills, description ≤ 500 runes, body under 64 KiB; the hub stores it as `<pluginId>-<name>` (`hello-world-hello`), read-only, tagged `plugin:<pluginId>`.
- Operator tool names are `<pluginId>_<tool>` with the id's dashes turned into underscores: `hello_world_hello`. Agents see the bare name `hello` through the hub's `plugin-<id>` registry row. Tool descriptions name no prefix (agents and operators see different names).
- The hub lists tools with the plugin's background credential (no `X-Ainsel-Context`); agent calls carry an agent credential and `X-Ainsel-Invocation-Id` (`^[A-Za-z0-9._:-]{1,128}$`), no context; operator calls carry a user credential.
- Backend rule from the guide: answer `401 {"error":"missing credential"}` when `X-Ainsel-Credential` is missing; never fall back to the plugin's own identity for a question about the caller.
- UI: only `react`, `react/jsx-runtime`, `@ainsel/plugin-sdk` (+ `react-dom`, `react-dom/client`) are import-map specifiers; CSS classes prefixed with the plugin id; colours from console tokens. The SDK is still not published (its package `main` is TypeScript source) — keep plain `fetch` (#2).

## Review Focus

- `tools/list` with no headers at all still lists `hello` (the hub's sync call).
- An agent call (credential + invocation id, no context) gets a useful answer naming the invocation, not an error.
- `/api/hello` without credential → 401, with a malformed context but a credential → 200 without `caller`.
- The shipped manifest strict-decodes under the new package and every `skills[].path` is served by the binary.
- No doc or description still says `hello-world_hello`.

---

### Task 1: Re-vendor the manifest, declare audience and a skill, serve it

**Files:** `internal/manifest/manifest.go`, `internal/manifest/manifest_test.go`, `ainsel-plugin.json`, `skills/hello/SKILL.md` (new), `assets.go`, `internal/server/server.go`, `internal/server/manifest_routes.go`, tests beside them.

- [ ] Step 1: Copy both manifest files from `git -C <ainsel> show b20eba1:shared/api/plugin/manifest.go` (and `_test.go`), rename the package, keep/update the vendoring header.
- [ ] Step 2: Failing tests: the shipped manifest parses, `ToolAudience("hello") == "both"`, it has exactly one skill named `hello` with path `/skills/hello/SKILL.md`; `GET /skills/hello/SKILL.md` answers 200 with `Content-Type: text/markdown; charset=utf-8` and a body under 64 KiB that names the `hello` tool; `CheckManifestRoutes` fails when a `skills[].path` is not served.
- [ ] Step 3: Implement: update the manifest JSON, write `skills/hello/SKILL.md` (for the agent reading it: when to call `hello`, what the answer looks like, that an error means the runtime sent no credential), embed and serve it, extend `CheckManifestRoutes` to skills.
- [ ] Step 4: `go test ./... && go vet ./...` pass. Commit `feat: declare tool audience and ship a skill`.

### Task 2: Credential rule and agent calls

**Files:** `internal/api/hello.go` (+ test), `internal/mcp/server.go` (+ test), `internal/hub/caller.go` (+ test).

- [ ] Step 1: Failing tests: `GET /api/hello` without `X-Ainsel-Credential` → 401 `{"error":"missing credential"}`; with a credential and no context → 200, no `caller`; MCP `tools/list` with no headers lists `hello` whose description contains no `hello-world_` / `hello_world_`; an agent call (credential + `X-Ainsel-Invocation-Id: inv-1234abcd`, no context) returns text naming `inv-1234abcd`; an invalid invocation id (fails `^[A-Za-z0-9._:-]{1,128}$`) is ignored; a user call still greets the username.
- [ ] Step 2: Implement: `hub.InvocationIDFromRequest(r) string` (validated, "" when absent/invalid), `hub.WithInvocationID` / `InvocationIDFromContext`; the MCP HTTP context func stores caller and invocation id; the API handler enforces the 401.
- [ ] Step 3: `go test ./... && go vet ./...` pass. Commit `feat: refuse calls without a credential and read the invocation id`.

### Task 3: Docs

**Files:** `README.md`, `docs/*.md` except `docs/design` and `docs/plans`.

- [ ] Step 1: Replace every `hello-world_hello` with the underscore rule (`hello_world_hello`) and explain operator vs agent naming, the `plugin-<id>` registry row, audiences (`agent` / `operator` / `both`, absent = `both`), how the hub lists (background credential) and calls (agent or user credential) tools, and `X-Ainsel-Invocation-Id`.
- [ ] Step 2: `docs/manifest.md`: `mcp.audience`, `skills[]` and their limits; fix "up to 32 characters" in `docs/getting-started.md` to 2–31.
- [ ] Step 3: `docs/getting-started.md`: replace the standalone-only loop with AInsel's dev loop (dev install with `plugins.requireSignature: false`, build + push, deploy the chart into the AInsel namespace — the chart renders the `Plugin` CR — approve permissions, watch Ready); keep `make test` / `make run` as a smoke check for the manifest, UI and MCP routes, and say `/api/hello` answers 401 standalone.
- [ ] Step 4: `docs/backend.md`: the 401 rule, background credential fetched when needed (5-minute TTL), the visibility lookup pattern (`POST /api/v1/plugin-context/visible`) and AInsel's copyable `visibility_test.go`. `docs/ui.md`: class prefix, console CSS tokens, the 14 primitives as available in the console but not installable (#2). `docs/packaging.md`: uninstall deletes only the `Plugin` CR, the `plugin-<id>` row and skill rows; resources the plugin created stay.
- [ ] Step 5: `docs/open-contracts.md`: #5 and #9 move to Resolved (what landed); #2 narrowed (SDK not published); #7 open; add #11 (per-run cost beyond 7 days). Link AInsel's `docs/plugin-reference.md` and `docs/writing-a-plugin.md` as the contract.
- [ ] Step 6: Commit `docs: describe tool audiences, skills and the dev loop`.

### Task 4: UI on the published SDK

AInsel PR #135 is merged (main `cc0738c`) and `@ainsel/plugin-sdk@1.1.0` is on npm (published by AInsel's `plugin-sdk.yml`), which resolves #2.

**Files:** `ui/package.json`, `ui/pnpm-lock.yaml`, `ui/vite.config.ts`, `ui/src/*` (+ tests), `ui/src/bundle.test.ts`.

- [ ] Step 1: `pnpm -C ui add -D @ainsel/plugin-sdk@^1.1` (react is already a dev dependency). `@ainsel/plugin-sdk` stays in the Vite `external` list.
- [ ] Step 2: Failing tests (vitest, with `@ainsel/plugin-sdk` mocked via `vi.mock`): the page calls `usePluginContext().api` for `GET /hello` instead of `fetch`, and renders the greeting and groups inside the SDK's `Panel`; the agent panel renders the last run through the SDK primitives; a 401 from the API renders a `Notice` saying the caller is not signed in; every class the UI emits starts with `hello-world-`. The bundle test asserts the built module imports `@ainsel/plugin-sdk` as a bare specifier and bundles none of it.
- [ ] Step 3: Implement with `usePluginContext()` (`api` is bound to `/api/v1/plugins/<id>/api`) and the primitives; delete the plain-`fetch` client and the hard-coded prefix. Colours only from console tokens.
- [ ] Step 4: `pnpm -C ui test && pnpm -C ui build && go test ./...` pass. Commit `feat: build the ui on the published plugin sdk`.
