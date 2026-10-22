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
only, nothing with side effects**. Slots name their component in the manifest:
`ui.slots` maps a slot id to an exported component name. Page components are
exported too — how the console picks one for a page entry is
[issue #3](https://github.com/ainsel-project/ainsel-plugin-template/issues/3):

```tsx
export { HelloPage } from "./HelloPage";
export { HelloAgentPanel } from "./HelloAgentPanel";
```

## Externals: never bundle React or the SDK

The build keeps these external (`ui/vite.config.ts`):

- `react`
- `react-dom`
- `react/jsx-runtime`
- `@ainsel/plugin-sdk`

The console provides them, so plugin components render with the console's own
React instance — two copies of React in one page is how plugin UI breaks. This
is a hard rule, not a style choice: `ui/src/bundle.test.ts` rebuilds the
bundle and fails if React's internals appear in it.

How exactly the console hands these to your module (import map, global, …) is
not defined yet — [issue #2](https://github.com/ainsel-project/ainsel-plugin-template/issues/2).
That is also why the template renders plain markup and does not import the
SDK: `usePluginContext()`, the hub client and the console primitives all sit
behind that contract.

## Calling your own backend: the proxy path

The browser never talks to the plugin; it only ever talks to AInsel. The hub
reverse-proxies, per enabled plugin:

- `/plugins/<id>/ui/*` → the plugin's UI assets
- `/plugins/<id>/api/*` → the plugin's backend API (authenticated user,
  scoped credential attached)
- `/plugins/<id>/mcp` → the plugin's MCP endpoint

So `ui/src/api.ts` uses the plugin-qualified absolute path:

```ts
fetch(`/plugins/hello-world/api/hello${query}`)
```

It needs no configuration and works unchanged behind the proxy — but it hardcodes
the plugin id, so rename it when you copy the template
([getting-started.md](getting-started.md)).

It is also why the page cannot be opened on its own: `make run` serves the bundle
at `/ui/index.js` but has nothing at `/plugins/<id>/api/…`, so standalone the
fetch fails and the page renders its error state. Check the JSON endpoints
standalone; look at the page inside the console.

## Slot props

Each v1 slot renders your component with a fixed set of context props (from
the [plugin system design](design/2026-10-22-plugin-system-design.md)):

| Slot id | Where it renders | Context passed |
|---|---|---|
| `observability.section` | Observability — an extra tab/section | time range, scope filters |
| `invocation.panel` | Run/event detail, next to the transcript | invocation id, agent name, transcript access |
| `agent.panel` | Agent detail | agent name |
| `persona.panel` | Persona detail / editor | persona id |

A slot with no contributing plugin renders nothing; plugins in one slot render
in a stable order. The template fills `agent.panel` with
`HelloAgentPanel({ agentName })`, which greets that agent through the plugin's
own API.

## States you must handle

Each page/slot renders inside an error boundary the console provides, but
within your component, plan for every fetch state as data. `ui/src/useHello.ts`
is the pattern: a `loading | error | ok` union, reload when the input changes,
and a superseded request can no longer settle the state — a slow answer for an
old agent never overwrites the current one. Render a compact error inline
("Could not reach hello-world"); a broken plugin must never take the host page
down.
