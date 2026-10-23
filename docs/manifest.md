# The manifest

`ainsel-plugin.json` is the source of truth: the repo holds it, `assets.go`
embeds it, the binary serves it byte-for-byte at `GET /ainsel-plugin.json`, and
AInsel's reconciler fetches and validates it when you install. The same
package that validates it over there (`internal/manifest/`, vendored from
AInsel's `shared/api/plugin` on `main` at commit `cc0738c` — see
[issue #7](https://github.com/ainsel-project/ainsel-plugin-template/issues/7))
runs here at startup, so an invalid manifest means the plugin refuses to
start rather than fails to install.

The field-by-field table here is the template's reading of AInsel's
[plugin reference](https://github.com/ainsel-project/ainsel/blob/main/docs/plugin-reference.md#manifest-fields);
where the two differ, the reference is right and this page is stale.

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
  "mcp": { "path": "/mcp", "audience": { "hello": "both" } },
  "skills": [
    {
      "name": "hello",
      "description": "How agents use the hello-world plugin's hello tool",
      "path": "/skills/hello/SKILL.md"
    }
  ],
  "permissions": ["invocations:read"]
}
```

## Fields

| Field | Required | Rule |
|---|---|---|
| `id` | yes | Slug matching `^[a-z][a-z0-9-]{0,29}[a-z0-9]$` — 2 to 31 characters, and it may not end in `-`. Used everywhere as *the* name: the hub proxy path (`/api/v1/plugins/<id>/…`), the `Plugin` resource's `metadata.name`, the label `ainsel.dev/plugin`, and the prefix of your MCP tool names in AInsel. |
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
| `mcp.audience` | no | Tool name → `agent` \| `operator` \| `both`. A tool the map does not name is `both`; an empty tool name or any other value is rejected. Manifest API 1.1 — see [Who a tool is for](#who-a-tool-is-for). |
| `skills` | no | At most 20 skill documents the plugin serves itself. Manifest API 1.1 — see [Skills](#skills). |
| `skills[].name` | yes | Slug matching `^[a-z][a-z0-9-]{0,48}[a-z0-9]$`, unique within the manifest. The hub stores the row as `<pluginId>-<name>` — `hello-world-hello` here. |
| `skills[].description` | no | At most 500 characters, counted in runes. Empty parses and shows as an empty summary in the skill list. |
| `skills[].path` | yes | [Path rule](#path-rules); where the plugin serves the body. The body the hub fetches has to be under 64 KiB. |
| `permissions` | no | Entries from the closed vocabulary below; an unknown name is rejected, so a plugin cannot ask for more than the platform knows. The admin approves the declared set at install. |

### Path rules

Every path in the manifest (`ui.entry`, `ui.pages[].path`, `api.basePath`,
`mcp.path`, `skills[].path`) has to survive being joined onto a mount prefix and
re-checked by the proxy at request time, so the rules are strict:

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

## Who a tool is for

`mcp.audience` says, per tool, who may see and call it:

| Audience | Listed and callable through | Never |
|---|---|---|
| `agent` | the agent endpoint the hub serves for your plugin | AInsel's MCP server — not even for an admin |
| `operator` | AInsel's MCP server | the agent endpoint |
| `both` (the default for an unlisted tool) | both | — |

The split is enforced by the host, not by the plugin: an agent asking for an
operator tool gets "tool not found", and AInsel's MCP server never lists an
agent-only tool. Declare the audience anyway, even when it is `both` — a tool
that means "everyone" and a tool that was never thought about should not read the
same in the manifest, and a later reader cannot tell which one you meant.

The template's `hello` declares `both`, so both halves of the surface are
exercised; `internal/server/manifest_routes_test.go` pins that the shipped
manifest says it.

## Names: what each caller types

One tool, two names, because two callers reach it through different doors:

```
your tool:   hello                                    (plugin id: hello-world)
operator:    hello_world_hello                        AInsel's MCP server
agent:       hello                                   the plugin-hello-world row
```

Operator-facing tools are qualified with the plugin id, and the id's dashes turn
into underscores in the process: `hello-world` + `hello` → `hello_world_hello`.
A plugin `mem0-cache` serving `get_entry` is offered as `mem0_cache_get_entry`.
Two plugins can therefore never collide, and a name that would shadow one of
AInsel's built-in tools is skipped rather than shadowing it.

Agents see the bare name. The hub keeps a registry row called `plugin-<id>`
(`plugin-hello-world`) pointing at the hub's own agent endpoint for your plugin,
and an agent image that attaches that row gets your tools with their own names —
no plugin URL, credential or secret ever lands in an agent pod.

That is why the `id` has to be a short, stable slug: it is a prefix a human reads.
It is also why the tool description names neither prefix — `hello`'s says
*"Greet the caller, or the agent named by name."* and nothing about what it is
called over there. A description that read "call me `hello_world_hello`" would be
a wrong instruction for every agent, and `internal/mcp/server_test.go` pins that
it names no prefix.

## Skills

A skill is a markdown document an agent loads when it needs to know how to use
something — and a plugin can contribute one instead of leaving it to be written
by hand. The plugin serves the body; the hub fetches it from a verified endpoint
and owns the row:

- the row is named `<pluginId>-<name>` — `hello-world-hello` — and a plugin cannot
  claim a row a user owns;
- it carries the tag `plugin:<pluginId>` and `managedBy: plugin`, so nobody can
  edit it through the API: it changes when the plugin ships a new version and the
  manifest is re-read, and not before;
- at most 20 skills per manifest, each description at most 500 runes;
- the body has to come back **under 64 KiB** — over that the hub rejects it
  rather than storing half of it.

The name slug is looser than the plugin id's (`^[a-z][a-z0-9-]{0,48}[a-z0-9]$`,
so up to 50 characters) because it is namespaced by the plugin id anyway.

The template ships one: `skills/hello/SKILL.md`, served at
`GET /skills/hello/SKILL.md` as `text/markdown`, and named by the manifest. It is
written for the agent who will read it — when to call the tool, what the answer
looks like, and what an answer without a name in it means. Write yours the same
way; a skill that only restates the tool's description is a row nobody learns
anything from.

A declared path with no document behind it is a broken install, not a cosmetic
one, so `server.CheckManifestRoutes` refuses to start the process when a
`skills[].path` names something the embedded tree does not hold
([structure.md](structure.md)).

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
slot, declares an audience for its tool, and keeps every skill rule.

One note on versions: `component`, `visibility`, `mcp.audience` and `skills[]`
are the manifest `1.1` additions, and the shipped manifest uses all four — so it
targets `pluginApi: "1.1"`, the host's own minor. A `1.0` manifest stays valid on
this host; a `1.2` one is refused with reason `Incompatible` rather than partly
understood ([mcp.md](mcp.md), [skills](#skills)).
