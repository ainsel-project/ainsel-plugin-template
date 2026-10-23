# The UI

The console loads your UI as an ES module at runtime — no iframe, no separate
login. It imports the module named by the manifest's `ui.entry` through the
hub proxy and renders your components inside the console's own tree, with the
console's theme.

## One bundle, exports only

`ui/` is a pnpm package built by Vite in library mode into a single ES file,
`ui/dist/index.js` (unminified on purpose: the template bundle is meant to be
read, and the bundle test asserts on its text). The Go binary embeds it and
serves it under `/ui/`.

`src/index.tsx` is the module the console imports. It exports **components
only, nothing with side effects**. Both kinds of contribution name their
component in the manifest: `ui.slots` maps a slot id to an exported name, and
since manifest API 1.1 `ui.pages[].component` names the component for a page
(empty means the module's `default` export). The console reads that name off
the module and renders it:

```tsx
export { HelloPage } from "./HelloPage";
export { HelloAgentPanel } from "./HelloAgentPanel";
```

## Externals: never bundle React or the SDK

The build keeps these external (`ui/vite.config.ts`):

- `react`
- `react-dom`
- `react-dom/client`
- `react/jsx-runtime`
- `@ainsel/plugin-sdk`

The console provides them, so plugin components render with the console's own
React instance — two copies of React in one page is how plugin UI breaks. This
is a hard rule, not a style choice: `ui/src/bundle.test.ts` rebuilds the
bundle and fails if React's internals appear in it.

The mechanism is an **import map** in the console's own document, which answers
exactly those five specifiers and nothing else — so a bare import of anything
else fails to resolve in the browser rather than quietly bundling a second
copy. Each specifier maps to a small shim the console serves, backed by the
module the console already loaded.

## The SDK: defined, not yet installable

`@ainsel/plugin-sdk` is the console's own package: `usePluginContext()` (the
plugin id, the caller, `theme`, `navigate`, and `hub`/`api` HTTP clients), the
console's primitives (`Button`, `Panel`, `Tabs`, `Tag`, `Notice`, `Field`,
`Input`, `Select`, `Textarea`, `Dot`, `RegisterTable`, `Markdown`,
`TimeSeriesChart`, `Sparkbar`) and the manifest/slot types. It is **available at
runtime** in the console, and **not installable** outside the AInsel repo — it
is not published to npm, only consumed as a workspace package there:
[issue #2](https://github.com/ainsel-project/ainsel-plugin-template/issues/2).

That is why the template's components render plain markup and import nothing
from it: the specifier resolves at runtime, but `pnpm add @ainsel/plugin-sdk`
does not, so the template cannot type-check against it. The page reads what it
needs (the caller, the last invocation) out of its own API reply instead — the
same information, without the dependency.

## Calling your own backend: the proxy path

The browser never talks to the plugin; it only ever talks to AInsel. The hub
reverse-proxies, per enabled and Ready plugin:

- `/api/v1/plugins/<id>/ui/*` → the plugin's UI assets
- `/api/v1/plugins/<id>/api/*` → the plugin's backend API (authenticated user,
  scoped credential attached)
- `/api/v1/plugins/<id>/mcp` → the plugin's MCP endpoint

Only `/api/v1` is published by AInsel's ingress, so the path is absolute from
the origin and needs no configuration:

```ts
fetch(`/api/v1/plugins/hello-world/api/hello${query}`)
```

It hardcodes the plugin id, so rename it when you copy the template
([getting-started.md](getting-started.md)). It is absolute-from-origin, which
has one cost: a console served under a sub-path resolves
`/api/v1/plugins/<id>/api/…` against the origin root, not under that sub-path.
The SDK's `api` client builds the path off the console's own base URL and is the
way to outgrow that — one more thing waiting on
[issue #2](https://github.com/ainsel-project/ainsel-plugin-template/issues/2).

It is also why the page cannot be opened on its own: `make run` serves the bundle
at `/ui/index.js` but has nothing at `/api/v1/plugins/<id>/api/…`, so standalone
the fetch fails and the page renders its error state. Check the JSON endpoints
standalone; look at the page inside the console.

## Where your page and slots appear

A page's route is `/p/<pluginId><page.path>` — the manifest's `path: "/"` is
`/p/hello-world`. The splat after it matches whole leading segments of your
page paths (longest first, so `/mem` never matches a page at `/memories`).
A page with `visibility: "admin"` is left out of the navigation for non-admins,
and its route sends a non-admin back to the dashboard.

## Slot props

Each v1 slot renders your component with exactly these props (the console's
`slots.ts` is the source):

| Slot id | Where it renders | Props |
|---|---|---|
| `observability.section` | Observability, one panel per contributing plugin, after the built-in ones | `{ range: string }` |
| `invocation.panel` | Run/event detail, below the transcript | `{ invocationId: string; agentName: string }` |
| `agent.panel` | Agent detail, one tab per contributing plugin | `{ agentName: string }` |
| `persona.panel` | Persona detail, one tab per contributing plugin | `{ personaId: string }` |

**Page components get no props at all** — only slot components receive the
props above. Nothing else is handed to your code: no transcript, no scope
filters, no access to data you have to fetch yourself (see
[backend.md](backend.md)).

A slot with no contributing plugin renders nothing at all — no wrapper element;
plugins contributing to one slot render in plugin-id order. The template fills
`agent.panel` with `HelloAgentPanel({ agentName })`, which greets that agent
through the plugin's own API.

## States you must handle

Every page and slot renders inside an error boundary the console provides: a
component that throws is logged and replaced by a notice naming your plugin, and
one broken plugin never takes the host page or a sibling plugin down. That
covers the crash, not the ordinary failure — within your component, plan for
every fetch state as data. `ui/src/useHello.ts` is the pattern: a
`loading | error | ok` union, reload when the input changes, and a superseded
request can no longer settle the state — a slow answer for an old agent never
overwrites the current one. Render a compact error inline ("Could not reach
hello-world"); do not throw for a backend that is merely unreachable.
