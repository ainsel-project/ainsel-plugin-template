# Open contracts

The rule this template follows: **an integration point whose AInsel contract is
not defined yet is left out and tracked as an issue — never invented.** The
hello-world implements everything defined today (manifest schema and
`/ainsel-plugin.json`, the `Plugin` CR, slot ids, the permission vocabulary,
MCP over streamable HTTP) and no guessed version of the rest. Each gap below is
an open issue in this repo, labelled `blocked-on-ainsel`, stating the missing
contract, the AInsel phase expected to define it, and what the hello-world adds
once it exists.

| Contract | Issue | AInsel phase | What hello-world adds then |
|---|---|---|---|
| Scoped credential format and forwarded request headers — how the hub hands the plugin *caller ∩ grants* and how the plugin calls back | [#1](https://github.com/ainsel-project/ainsel-plugin-template/issues/1) | 3 / 4 | `internal/hub` client; `GET /api/hello` and the `hello` tool call the hub with `invocations:read` and echo the caller's identity |
| Sharing React and the SDK with plugin modules, plus SDK distribution outside the AInsel repo | [#2](https://github.com/ainsel-project/ainsel-plugin-template/issues/2) | 5 | Page and panel use `usePluginContext()` and the console primitives instead of plain markup |
| Page → component mapping — `ui.pages[]` has no component field, so a page's component cannot be declared | [#3](https://github.com/ainsel-project/ainsel-plugin-template/issues/3) | 5 | `HelloPage` wired to manifest page `/` through the new field |
| Group context and the visibility lookup — the caller's groups/roles and "which of these agents/personas can this caller read?" | [#4](https://github.com/ainsel-project/ainsel-plugin-template/issues/4) | 3 | The copyable visibility test; the agent panel shows that agent's last invocation |
| Local development loop against a dev AInsel — run your code, see it in a running hub | [#5](https://github.com/ainsel-project/ainsel-plugin-template/issues/5) | none yet | A documented dev loop in [getting-started.md](getting-started.md) replacing today's standalone-only loop |
| Trusted identities for keyless cosign signatures from GitHub Actions (Fulcio issuer + workflow identity) | [#6](https://github.com/ainsel-project/ainsel-plugin-template/issues/6) | 2 | Signed releases deploy into signature-requiring installs; the dev note about `plugins.requireSignature` off goes away |
| The AInsel manifest package as a published Go module — `internal/manifest/` is vendored from AInsel `shared/api/plugin` | [#7](https://github.com/ainsel-project/ainsel-plugin-template/issues/7) | 1 (once the module is importable) | Delete the vendored package; import `shared/api/plugin` |

## Reading the gaps

The practical effect today: the page shows one backend call's result in plain
markup (no user/groups — #2), the panel greets the agent but cannot fetch its
last invocation (#1, #4), and the tool greets without knowing who called
(#1). The chart, manifest, release mechanics and the standalone run are all
final.

Same rule, same label: if you extend this template and hit an undefined
contract, open the issue first, leave the code out, and say so in the issue
what will be added when it lands.
