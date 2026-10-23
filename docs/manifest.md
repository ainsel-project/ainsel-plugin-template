# The manifest

`ainsel-plugin.json` is the source of truth: the repo holds it, `assets.go`
embeds it, the binary serves it byte-for-byte at `GET /ainsel-plugin.json`, and
AInsel's reconciler fetches and validates it when you install. The same
package that validates it over there (`internal/manifest/`, vendored from
AInsel's `shared/api/plugin` — see
[issue #7](https://github.com/ainsel-project/ainsel-plugin-template/issues/7))
runs here at startup, so an invalid manifest means the plugin refuses to
start rather than fails to install.

The shipped manifest:

```json
{
  "id": "hello-world",
  "displayName": "Hello World",
  "version": "0.1.0",
  "description": "Example plugin: one page, one slot, one API route, one MCP tool.",
  "pluginApi": "1.1",
  "ui": {
    "entry": "/ui/index.js",
    "pages": [{ "path": "/", "label": "Hello", "section": "Plugins", "icon": "hand", "component": "HelloPage" }],
    "slots": { "agent.panel": "HelloAgentPanel" }
  },
  "api": { "basePath": "/api" },
  "mcp": { "path": "/mcp" },
  "permissions": ["invocations:read"]
}
```

## Fields

| Field | Required | Rule |
|---|---|---|
| `id` | yes | Slug matching `^[a-z][a-z0-9-]{0,29}[a-z0-9]$` — 1 to 32 characters, and it may not end in `-`. Used everywhere as *the* name: the hub proxy path (`/api/v1/plugins/<id>/…`), the `Plugin` resource's `metadata.name`, the label `ainsel.dev/plugin`, and the prefix of your MCP tool names in AInsel. |
| `displayName` | yes | Non-empty; shown in the console before the plugin has been reached. |
| `version` | yes | Non-empty; the API and the MCP endpoint report this exact value, because they read it from the parsed manifest. |
| `description` | no | One line about what the plugin does. |
| `pluginApi` | yes | `"MAJOR.MINOR"` — nothing else: no patch part, no prerelease suffix. Compatible with a host when the majors are equal and your minor is not greater than the host's. AInsel implements `1.1`; a `1.0` manifest stays valid. |
| `ui.entry` | with `ui` | Plugin-relative path of the ES module the console imports (`/ui/index.js`). |
| `ui.pages[]` | no | Navigation entries: `path` (required, unique within the manifest, relative to the plugin's namespace), `label`, `section`, `icon`, `component`, `visibility`. See below. |
| `ui.pages[].component` | no | Name of the exported component that renders the page, matching `^[A-Za-z_$][A-Za-z0-9_$]*$`. Empty means the module's `default` export. The console reads exactly that name out of your entry module, so the export has to exist ([ui.md](ui.md)). |
| `ui.pages[].visibility` | no | Only `""` (public) or `"admin"`. An admin-only page is left out of the navigation for everyone else and its route redirects non-admins. |
| `ui.slots` | no | Slot id → exported component name. Keys outside the closed slot list are rejected. |
| `api.basePath` | with `api` | Prefix the backend API is served under; the hub mounts it at `/api/v1/plugins/<id>/api`. |
| `mcp.path` | with `mcp` | Path of the MCP endpoint (streamable HTTP); the hub mounts it at `/api/v1/plugins/<id>/mcp`. |
| `permissions` | no | Entries from the closed vocabulary below; an unknown name is rejected, so a plugin cannot ask for more than the platform knows. The admin approves the declared set at install. |

### Path rules

Every path in the manifest (`ui.entry`, `ui.pages[].path`, `api.basePath`,
`mcp.path`) has to survive being joined onto a mount prefix and re-checked by
the proxy at request time, so the rules are strict:

- must start with `/`;
- allowed characters only: `A-Z` `a-z` `0-9` `.` `_` `~` `-` `/`;
- rejected: `%` (no percent-encoding, so no encoded traversal), `\`, `?`, `#`,
  empty segments (`//`), and `.` or `..` segments;
- a single trailing `/` is allowed for `api.basePath` only.

A path that passes a lax local check but breaks these rules ships a plugin
whose routes answer 400 at runtime, which is why the vendored package enforces
all of it at startup.

## Closed permission vocabulary (v1)

`agents:read`, `agents:write`, `agent-images:read`, `agent-images:write`,
`connectors:read`, `connectors:write`, `invocations:read`, `mcp-servers:read`,
`mcp-servers:write`, `observability:read`, `personas:read`, `personas:write`,
`skills:read`, `skills:write`, `triggers:read`, `triggers:write`

Sixteen names, grouped by resource, read before write — the same order as
`manifest.Permissions` in the vendored package. Declare only what you use. The hub enforces the grant on forwarded requests — a forwarded credential
carries *the caller's permissions ∩ this plugin's approved set*, so a
permission you never declared is not available to your plugin even to a user
who holds it. A plugin upgrade that widens the set stays disabled until an
admin re-approves.

## Closed slot vocabulary (v1)

`observability.section`, `invocation.panel`, `agent.panel`, `persona.panel`

Each slot hands your component a fixed set of context props — see the table in
[ui.md](ui.md). A slot key outside this list fails validation.

## The `id` prefixes your MCP tool names

Your tool `hello` is qualified as `hello-world_hello` — plugin id, underscore,
tool name — so two plugins can never collide. That is why the id must be a
short, stable slug, and why the template's tool description says its qualified
name out loud (see [mcp.md](mcp.md)). Listing it in AInsel's tool set is phase
6 and not built yet —
[issue #9](https://github.com/ainsel-project/ainsel-plugin-template/issues/9).

## How validation behaves

`manifest.Parse` (in `internal/manifest/manifest.go`):

- rejects bodies over **256 KiB** before parsing — plugins are untrusted;
- rejects anything that is not valid JSON, with the decoder's position;
- **rejects unknown fields** (a strict decode) — a key the schema does not
  know is a typo or an invention, and silently dropping it would change the
  plugin's meaning;
- `Validate` then reports *all* problems joined into one error, so you see
  every field to fix at once.

Run it against your own manifest any time: the binary does it at startup, and
`internal/manifest/manifest_test.go` pins that the shipped manifest parses,
targets a host-compatible `pluginApi`, names real exports for its page and
slot, and fills a known slot.

One note on versions: `component` and `visibility` are the manifest `1.1`
additions and are used by the shipped manifest. What is still not committed in
AInsel — a per-tool audience and plugin-shipped `skills` — stays out of this
manifest, and is tracked as
[issue #9](https://github.com/ainsel-project/ainsel-plugin-template/issues/9)
([open-contracts.md](open-contracts.md)).
