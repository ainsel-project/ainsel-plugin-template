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

## Fields

| Field | Required | Rule |
|---|---|---|
| `id` | yes | Slug matching `^[a-z][a-z0-9-]{1,30}$`. Used everywhere as *the* name: the hub proxy path (`/plugins/<id>/…`), the `Plugin` resource's `metadata.name`, the label `ainsel.dev/plugin`, and the prefix of your MCP tool names in AInsel. |
| `displayName` | yes | Non-empty; shown in the console before the plugin has been reached. |
| `version` | yes | Non-empty; the API and the MCP endpoint report this exact value, because they read it from the parsed manifest. |
| `description` | no | One line about what the plugin does. |
| `pluginApi` | yes | `"MAJOR.MINOR"`. Compatible with a host when the majors are equal and your minor is not greater than the host's. AInsel implements `1.0`. |
| `ui.entry` | with `ui` | Plugin-relative path of the ES module the console imports (`/ui/index.js`). |
| `ui.pages[]` | no | Navigation entries: `path` (required, unique, relative to the plugin's namespace), `label`, `section`, `icon`. There is **no component field** — how a page maps to an exported component is [issue #3](https://github.com/ainsel-project/ainsel-plugin-template/issues/3). |
| `ui.slots` | no | Slot id → exported component name. Keys outside the closed slot list are rejected. |
| `api.basePath` | with `api` | Prefix the backend API is served under; the hub mounts it at `/plugins/<id>/api`. |
| `mcp.path` | with `mcp` | Path of the MCP endpoint (streamable HTTP). |
| `permissions` | no | Entries from the closed vocabulary below; an unknown name is rejected, so a plugin cannot ask for more than the platform knows. The admin approves the declared set at install. |

All manifest paths must start with `/` and must not contain `..`.

## Closed permission vocabulary (v1)

`agent-images:read`, `agents:read`, `agents:write`, `invocations:read`,
`observability:read`, `personas:read`, `personas:write`, `skills:read`,
`skills:write`

Declare only what you use. The hub enforces the grant on forwarded requests; a
plugin upgrade that widens the set stays disabled until an admin re-approves.

## Closed slot vocabulary (v1)

`observability.section`, `invocation.panel`, `agent.panel`, `persona.panel`

Each slot hands your component a fixed set of context props — see the table in
[ui.md](ui.md). A slot key outside this list fails validation.

## The `id` prefixes your MCP tool names

Your tool `hello` is listed in AInsel as `hello-world_hello` — plugin id,
underscore, tool name — so two plugins can never collide. That is why the id
must be a short, stable slug, and why the template's tool description says its
qualified name out loud (see [mcp.md](mcp.md)).

## How validation behaves

`manifest.Parse` (in `internal/manifest/manifest.go`):

- rejects bodies over **256 KiB** before parsing — plugins are untrusted;
- rejects anything that is not valid JSON, with the decoder's position;
- **rejects unknown fields** — a key the schema does not know is a typo or an
  invention, and silently dropping it would change the plugin's meaning;
- `Validate` then reports *all* problems joined into one error, so you see
  every field to fix at once.

Run it against your own manifest any time: the binary does it at startup, and
`internal/manifest/manifest_test.go` pins that the shipped manifest parses,
targets a host-compatible `pluginApi`, and fills a known slot.

One note on versions: AInsel plans manifest fields for tool audience,
plugin-shipped skills and admin-only page visibility as plugin API `1.1`.
Under `pluginApi: "1.0"` you cannot use them yet — unknown fields are
rejected.
