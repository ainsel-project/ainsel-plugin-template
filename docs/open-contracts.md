# Open contracts

The rule this template follows: **an integration point whose AInsel contract is
not defined yet is left out and tracked as an issue — never invented.** The
hello-world implements everything defined today — the manifest schema and
`/ainsel-plugin.json`, the `Plugin` CR, the hub proxy's headers, the scoped
credential and the caller context, the slot ids and the permission vocabulary,
MCP over streamable HTTP — and no guessed version of the rest.

Each open gap below is an issue in this repo labelled `blocked-on-ainsel`,
stating the missing contract and what the hello-world adds once it exists.

## Still open

| Contract | Issue | AInsel phase | What hello-world adds then |
|---|---|---|---|
| **SDK distribution** — the console's import map shares React and `@ainsel/plugin-sdk` with plugin modules, but the package is not published anywhere a plugin project can install it from, so a plugin cannot import or type-check against it | [#2](https://github.com/ainsel-project/ainsel-plugin-template/issues/2) | 5 (publish side) | Page and panel use `usePluginContext()` and the console primitives instead of plain markup, and the backend call goes through the SDK's `api` client — which builds its path from the console's base URL, so a console served under a sub-path works too |
| **Local development loop** against a dev AInsel — run your code, see it in a running hub | [#5](https://github.com/ainsel-project/ainsel-plugin-template/issues/5) | none yet | A documented dev loop in [getting-started.md](getting-started.md) replacing today's standalone-only loop |
| **The AInsel manifest package as a published Go module** — `internal/manifest/` is vendored from AInsel `shared/api/plugin` | [#7](https://github.com/ainsel-project/ainsel-plugin-template/issues/7) | 1 (once the module is importable) | Delete the vendored package; import `shared/api/plugin` |
| **MCP aggregation, tool audience and plugin-shipped skills** — AInsel listing plugin tools, `mcp.audience`, top-level `skills[]`, and the `X-Ainsel-Invocation-Id` those calls carry | [#9](https://github.com/ainsel-project/ainsel-plugin-template/issues/9) | 6 (in progress, not committed) | Re-vendor the manifest with the new fields, declare `mcp.audience` for `hello`, ship and serve one skill, and resolve the caller in the tool through `GET /api/v1/plugin-context` — an aggregated tool call carries a credential and an invocation id, not a context |

## Reading the gaps

The practical effect today: the page and the panel are plain markup rather than
console primitives, and the API path is absolute from the origin because nothing
installable builds it for you (#2). The MCP endpoint answers today, but no AInsel
tool list contains its tool (#9). Everything else the hello-world needs is
defined and used.

Same rule, same label: if you extend this template and hit an undefined
contract, open the issue first, leave the code out, and say so in the issue
what will be added when it lands.

## Resolved

Contracts that landed, and what the template does with them now.

| Was | Issue | What landed |
|---|---|---|
| Scoped credential format and forwarded request headers — how the hub hands the plugin *caller ∩ grants* and how the plugin calls back | [#1](https://github.com/ainsel-project/ainsel-plugin-template/issues/1) | The hub strips `Authorization`, `Cookie`, `X-Ainsel-*` and `X-Forwarded-*` and adds `X-Ainsel-Plugin-Id`, `X-Ainsel-Forwarded-Prefix` and, for api/mcp requests by an authenticated user, `X-Ainsel-Credential` (`ainselp_` JWT, 5 minutes) and `X-Ainsel-Context` (base64url JSON: caller, groups, permissions, invocation id). Landed as `internal/hub/`: the caller is decoded (a bad value is "no caller", never a 500), the credential is replayed as `Authorization: Bearer` against `HUB_URL`. `GET /api/hello` answers with `caller` and, for a named agent, `lastInvocation`; the MCP tool greets the caller by name. Details: [backend.md](backend.md) |
| Page → component mapping — `ui.pages[]` had no component field, so a page's component could not be declared | [#3](https://github.com/ainsel-project/ainsel-plugin-template/issues/3) | Manifest API 1.1 added `ui.pages[].component` (an exported name, `^[A-Za-z_$][A-Za-z0-9_$]*$`; empty means `default`) and `visibility: "admin"`. The shipped manifest is `1.1` and names `HelloPage` for page `/`, which the console renders at `/p/hello-world`. Details: [manifest.md](manifest.md), [ui.md](ui.md) |
| Group context and the visibility lookup — the caller's groups/roles and "which of these agents/personas can this caller read?" | [#4](https://github.com/ainsel-project/ainsel-plugin-template/issues/4) | `GET /api/v1/plugin-context` (the caller's own context) and `POST /api/v1/plugin-context/visible` (`{"resourceType","names"}` → `{"visible":[…]}`), reached with the request's credential; a background job gets its own credential from `POST /api/internal/plugins/<id>/credentials`, scoped to `spec.groupAccess` and answered only for a pod IP the hub verified. The agent panel now shows that agent's last invocation. Details: [backend.md](backend.md) |
| Trusted identities for keyless cosign signatures from GitHub Actions (Fulcio issuer + workflow identity) | [#6](https://github.com/ainsel-project/ainsel-plugin-template/issues/6) | AInsel verifies keyless signatures and names the identities it trusts in its own values: `plugins.signing.keyless: [{issuer: https://token.actions.githubusercontent.com, subjectRegExp: …release.yml@refs/tags/v…}]`, with `plugins.requireSignature` defaulting to true. A dev install configures that instead of turning signature checks off. Details: [release.md](release.md) |
