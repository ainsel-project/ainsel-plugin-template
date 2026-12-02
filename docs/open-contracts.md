# Open contracts

The rule this template follows: **an integration point whose AInsel contract is
not defined yet is left out and tracked as an issue — never invented.** The
hello-world implements everything defined today — the manifest schema and
`/ainsel-plugin.json`, the `Plugin` CR, the hub proxy's headers, the scoped
credential and the caller context, the slot ids and the permission vocabulary,
MCP over streamable HTTP with a declared audience, a plugin-shipped skill — and
no guessed version of the rest.

## The contract lives in AInsel

Two pages define what a plugin may rely on, and this repo treats them as the
source of truth:

- [**plugin-reference.md**](https://github.com/ainsel-project/ainsel/blob/main/docs/plugin-reference.md) —
  the lookup table: every manifest field with its rule and the `pluginApi` minor
  that introduced it, the path rules, the version rule, the slot catalogue, the
  permission vocabulary and its route table, tool audiences, the headers a plugin
  receives, and the `Plugin` status reasons in the order they are checked.
- [**writing-a-plugin.md**](https://github.com/ainsel-project/ainsel/blob/main/docs/writing-a-plugin.md) —
  the walkthrough: versions to pick, the dev loop, the manifest, the UI on the
  SDK, the credential rule and the visibility lookup, naming and audience,
  background work, skills, packaging, signing, and what an uninstall leaves.

Both are verified against AInsel `main` at `cc0738c`. The manifest parser is not
a copy: the template imports `shared/api/plugin` from AInsel's Go module
(`github.com/ainsel-project/ainsel/shared/api`, pinned in `go.mod`), so the
rules enforced here are the ones the hub enforces there. Where a page here
and one of those two disagree, those two are right and this page is stale —
say so, and the page gets fixed. One page runs ahead of that commit: the slot
catalogue here states that `agentName` is the agent's id in both agent slots,
which is the contract AInsel decided in
[ainsel#170](https://github.com/ainsel-project/ainsel/issues/170) and is merging
in [ainsel#171](https://github.com/ainsel-project/ainsel/pull/171) — see #13 below.

Each open gap below is an issue in this repo labelled `blocked-on-ainsel`,
stating the missing contract and what the hello-world adds once it exists.

## Still open

| Contract | Issue | What hello-world adds then |
|---|---|---|
| **The AInsel manifest package as a published Go module** — `internal/manifest/` is vendored from AInsel's `shared/api/plugin`, because no AInsel Go module is importable yet | [#7](https://github.com/ainsel-project/ainsel-plugin-template/issues/7) | Nothing but the swap: delete the vendored package and import `shared/api/plugin`. The rules it pins stay identical, so this is a dependency change, not a behaviour one |
| **Per-run cost beyond 7 days** — the only cost figure a plugin can reach per run is `GET /api/v1/observability/metrics/tokens/by-event`, which takes `range` `1h\|6h\|24h\|7d` (`tokens/by-subject` takes the same `range`; only the `tokens/timeseries` sparkline is fixed at 24 h), and invocation records carry no cost. A work view with a 30-day window cannot fill its own cost column | [#11](https://github.com/ainsel-project/ainsel-plugin-template/issues/11) | Nothing today: hello-world shows no cost, which is the honest state. The first plugin that wants one queries `range=7d`, shows cost for the runs inside that window, and marks anything older unknown rather than `$0` — until AInsel answers cost per invocation or event over an arbitrary window |
| **The console layout classes the example pages emit** — `stack`, `gap-sm`, `text-muted`, `text-sm`, `text-mono` are the sanctioned unprefixed classes (see [ui.md](ui.md) §CSS), but they exist only in a console build carrying [ainsel#398](https://github.com/ainsel-project/ainsel/pull/398) and the gap scale of [#399](https://github.com/ainsel-project/ainsel/pull/399); no released console has them yet, so a plugin copied from this template renders its pages unstyled on a console people actually run | not yet filed (`blocked-on-ainsel`) | Nothing to change in the markup — the classes are what a plugin should emit. What is owed is a console release to treat as the floor; until then `README.md` and `docs/ui.md` say the pages need the unreleased console |
| **The agent identity `agent.panel` hands out** — every AInsel released today fills `agent.panel` with the agent's **display name** (`Spec.DisplayName`) while `invocation.panel` fills its `agentName` with the agent's **id** (`metadata.name`), the value every agent-facing route resolves. Display names are editable, not guaranteed unique, and no API resolves them, so a panel that treats `agentName` as an identity finds nothing. The contract is now decided and implemented upstream — [ainsel#170](https://github.com/ainsel-project/ainsel/issues/170) / [ainsel#171](https://github.com/ainsel-project/ainsel/pull/171): `agentName` is the id in both slots, documented in the slot catalogue. What is still missing is a released AInsel carrying it | [#13](https://github.com/ainsel-project/ainsel-plugin-template/issues/13) | Nothing to add: the template already takes the documented contract — `HelloAgentPanel` passes `agentName` to the hub as `?agent=` and titles itself with the plugin's own name, so an id never renders as a label. What is still owed is the release note: until a console carrying the fix is the oldest this template supports, an older console hands the panel a display name, the hub resolves no agent by it, and the panel shows the greeting with no last run. Move to Resolved when that release is the minimum supported |

## Reading the gaps

The practical effect today: the manifest parser is a copy rather than an import,
so a rule change is a re-vendor (#7); nothing here claims to know what a run
older than the retention window cost (#11); the agent id `agent.panel` hands
out is a display name on every console shipped so far, so the template's own
panel shows no last run there (#13); and the layout classes the example pages use
need a console build newer than any released one, so those pages render unstyled
until that release is the floor. Everything else the hello-world needs is
defined, and used.

Same rule, same label: if you extend this template and hit an undefined
contract, open the issue first, leave the code out, and say so in the issue
what will be added when it lands.

## Resolved

Contracts that landed, and what the template does with them now.

| Was | Issue | What landed |
|---|---|---|
| The AInsel manifest package as an importable Go module — the template vendored `shared/api/plugin` as `internal/manifest/` because no AInsel Go module was importable | [#7](https://github.com/ainsel-project/ainsel-plugin-template/issues/7) | AInsel is public and `shared/api` is a Go module. The template imports `pluginapi "github.com/ainsel-project/ainsel/shared/api/plugin"` and `internal/manifest/` is gone; the drift pins (`TestShippedManifestIsValid`, `TestShippedManifestRejectsUnknownField` in `internal/server/manifest_routes_test.go`) now assert against the imported package. Pinned to an AInsel commit for now — AInsel has no `shared/api/vX.Y.Z` tag yet; switch `go.mod` to one when it cuts a tag for the module |
| Scoped credential format and forwarded request headers — how the hub hands the plugin *caller ∩ grants* and how the plugin calls back | [#1](https://github.com/ainsel-project/ainsel-plugin-template/issues/1) | The hub strips `Authorization`, `Cookie`, `X-Ainsel-*` and `X-Forwarded-*` and adds `X-Ainsel-Plugin-Id`, `X-Ainsel-Forwarded-Prefix` and, for api/mcp requests by an authenticated user, `X-Ainsel-Credential` (`ainselp_` JWT, 5 minutes) and `X-Ainsel-Context` (base64url JSON: caller, groups, permissions, invocation id). Landed as `internal/hub/`: the caller is decoded (a bad value is "no caller", never a 500), the credential is replayed as `Authorization: Bearer` against `HUB_URL`. `GET /api/hello` answers with `caller` and, for a named agent, `lastInvocation`; the MCP tool greets the caller by name. Details: [backend.md](backend.md) |
| The console's SDK, installable — plugin modules could import `@ainsel/plugin-sdk` at runtime but nothing could install it, so no plugin could type-check against it | [#2](https://github.com/ainsel-project/ainsel-plugin-template/issues/2) | `@ainsel/plugin-sdk` is on npm (`1.1.0`), versioned on its own with the minor tracking the plugin API — `@^1.1` for a `pluginApi: "1.1"` manifest, on AInsel 0.3.0 and later. The UI installs it as a dev dependency and is built on it: `usePluginContext()` for the caller, `theme` and `navigate`, the console's primitives instead of plain markup, and `api` for the plugin's own backend — a path built off the console's base URL, so a console under a sub-path works. Details: [ui.md](ui.md) |
| Map manifest pages to UI components — `ui.pages[]` had no component field, so a page's component could not be declared | [#3](https://github.com/ainsel-project/ainsel-plugin-template/issues/3) | Manifest API 1.1 added `ui.pages[].component` (an exported name, `^[A-Za-z_$][A-Za-z0-9_$]*$`; empty means `default`) and `visibility: "admin"`. The shipped manifest is `1.1` and names `HelloPage` for page `/`, which the console renders at `/p/hello-world`. Details: [manifest.md](manifest.md), [ui.md](ui.md) |
| Group context and the visibility lookup — the caller's groups/roles and "which of these agents/personas can this caller read?" | [#4](https://github.com/ainsel-project/ainsel-plugin-template/issues/4) | `GET /api/v1/plugin-context` (the caller's own context) and `POST /api/v1/plugin-context/visible` (`{"resourceType","names"}` → `{"visible":[…]}`), reached with the request's credential; a background job gets its own credential from `POST /api/internal/plugins/<id>/credentials`, scoped to `spec.groupAccess` and answered only for a pod IP the hub verified. The agent panel now shows that agent's last invocation. Details: [backend.md](backend.md) |
| Trusted identities for keyless cosign signatures from GitHub Actions (Fulcio issuer + workflow identity) | [#6](https://github.com/ainsel-project/ainsel-plugin-template/issues/6) | AInsel verifies keyless signatures and names the identities it trusts in its own values: `plugins.signing.keyless: [{issuer: https://token.actions.githubusercontent.com, subjectRegExp: …release.yml@refs/tags/v…}]`, with `plugins.requireSignature` defaulting to true. A dev install turns it off deliberately instead of every install turning it off by default. Details: [release.md](release.md) |
| A local development loop against a running dev AInsel — the standalone loop was the only one defined, so nothing said how to see a plugin in the console | [#5](https://github.com/ainsel-project/ainsel-plugin-template/issues/5) | AInsel's author guide states the loop and [getting-started.md](getting-started.md) §3 walks the template's side of it: a dev install with `plugins.requireSignature: false`, build and push (digest, not tag), `helm upgrade --install` into AInsel's namespace — the chart owns the `Plugin` CR, so redeploying and re-registering are one step — approve the declared permissions, then watch `kubectl get plugin` reach `Ready` and read the reason when it does not. `make test` / `make run` stay as the smoke check for the manifest, the bundle and the MCP routes |
| MCP aggregation, tool audience and plugin-shipped skills — nothing listed a plugin's tools, and `mcp.audience` and `skills[]` were uncommitted | [#9](https://github.com/ainsel-project/ainsel-plugin-template/issues/9) | Landed in manifest API 1.1 and in the hub. AInsel's MCP server registers each operator-facing tool as `<pluginId>_<tool>` (the id's dashes become underscores: `hello_world_hello`); agents get the bare names through the `plugin-<id>` registry row the hub maintains. The hub lists with the plugin's background credential — so `tools/list` answers with no caller header — and calls with the caller's own: a user's credential for an operator, an agent credential plus `X-Ainsel-Invocation-Id` for an agent. The manifest declares `mcp.audience: { "hello": "both" }` and one `skills[]` entry, served at `/skills/hello/SKILL.md` and stored as the read-only row `hello-world-hello`. Details: [mcp.md](mcp.md), [manifest.md](manifest.md) |
