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

## The SDK: install it, build on it

`@ainsel/plugin-sdk` is the console's own package, published to npm so a plugin
can build against it. It is what this template's UI is written on: the page and
the slot render the console's components and reach the plugin's backend through
the SDK's client, instead of shipping plain markup and a hand-written path.

```bash
pnpm add --save-dev @ainsel/plugin-sdk@^1.1 react
```

**Pick the version from the oldest AInsel you want to run on**. The `@^1.1`
SDK used by this template remains compatible with `pluginApi: "1.2"`; the signed
caller-context contract is enforced by the Go backend, not by a new UI SDK API.
Choose a newer SDK only when its own API is needed. Dev dependencies are enough
on purpose: at runtime the
console hands your module its own React and SDK, so neither ends up in your
bundle ([Externals](#externals-never-bundle-react-or-the-sdk)).

`usePluginContext()` is the host putting its hand in your component:

| Member | Meaning |
|---|---|
| `pluginId` | your own id |
| `user` | `{ sub, username, isAdmin, groups[] }` — the caller, from `GET /api/v1/plugin-context` |
| `hub` | HTTP client bound to `/api/v1` — the platform API, as the caller |
| `api` | HTTP client bound to `/api/v1/plugins/<id>/api` — your own backend |
| `navigate(to)` | in-app navigation, scoped to `/p/<id>` |
| `theme` | `'light'` or `'dark'`, for an effect that has to follow it |

It also exports the manifest and slot types (`SLOT_IDS`, `SlotProps`), so a slot
component's props are the host's declared shape rather than a guess.

**Primitives.** Render with the console's own components so your UI matches it
and follows the theme rather than fighting it: `Button`, `Panel`, `Tabs`, `Tag`,
`Notice`, `Field`, `Input`, `Select`, `Textarea`, `Dot`, `RegisterTable`,
`Markdown`, `TimeSeriesChart`, `Sparkbar` — all exported by the SDK. A page built
out of these looks native without a stylesheet; one built out of `div`s needs a
stylesheet and still gets the spacing wrong.

```tsx
import { Panel, Tag } from "@ainsel/plugin-sdk";

// `agentName` is the agent's id — a key for the API, not a label for the page.
// The data comes from the plugin's own API — see below.
export function HelloAgentPanel({ agentName }: { agentName: string }) {
  return (
    <Panel title="Hello">
      <Tag>hello-world</Tag> for <code>{agentName}</code>
    </Panel>
  );
}
```

## CSS: the classes are yours, the colours are the console's

There is no stylesheet hook in the manifest — you cannot ship a CSS file and have
the console load it. Two rules follow from mounting inside somebody else's
document:

- **Prefix every class you emit with your plugin id** — `hello-world-page`,
  `hello-world-row`. Your markup goes into the console's DOM, and an unprefixed
  `.panel` belongs to somebody else: either their rule styles your page or yours
  styles their chrome, and neither is visible until it is wrong on a real screen.
  The one exception is the console's layout classes (`stack`, `cluster`,
  `card-grid`, `text-muted`, `text-sm` and the rest of the list under "CSS" in
  AInsel's `docs/writing-a-plugin.md`): they are published for plugin pages, so
  emit them unprefixed. They exist only in a console build that includes them
  (ainsel-project/ainsel#398, #399); on an older console the page renders
  unstyled.
- **Take colour, spacing and radius from the console's CSS custom properties** —
  `--paper`, `--ink`, `--signal`, `--u`, `--radius` and the rest, which the
  console defines per theme. A literal `#0f172a` is a page that is wrong in dark
  mode; `var(--ink)` is the same page correct in both.

## Calling your own backend: the SDK's client

The browser never talks to the plugin; it only ever talks to AInsel. The hub
reverse-proxies, per enabled and Ready plugin:

- `/api/v1/plugins/<id>/ui/*` → the plugin's UI assets
- `/api/v1/plugins/<id>/api/*` → the plugin's backend API (authenticated user,
  scoped credential attached)
- `/api/v1/plugins/<id>/mcp` → the plugin's MCP endpoint

The plugin's own API is what `usePluginContext().api` is bound to, so the
ordinary call is a path relative to it:

```tsx
const { api } = usePluginContext();
const res = await api.get("/hello", { query: { agent } });
// → GET /api/v1/plugins/hello-world/api/hello?agent=builder
```

`api` is not a function: it is the console's `HttpClient` — `get`, `post`, `put`,
`patch`, `delete`, each answering with the parsed JSON — and the path is written
with a leading slash and no prefix (`"/hello"`, never
`"/api/v1/plugins/hello-world/api/hello"`). `ui/src/useHello.ts` is this call in
full and `ui/src/api.ts` names the slice of the client the template uses, which
is also what lets the hook be handed a fake in a test.

That is the reason to take the client rather than write the string: the client
builds the path off the console's own base URL, so a console served under a
sub-path resolves under that sub-path instead of at the origin root. The path in
the comment is what it produces for a console at the root — the one to read in
the network tab, and the one the plugin sees on the other end
([backend.md](backend.md) is its side of that request, credential included).

When the client is the wrong shape for a call — a stream, or something the five
typed methods do not cover — `hub` is the same client bound to `/api/v1`, and a
plain `fetch` against the mounted path works as well. What never works is a
request to the plugin's own address: the browser has no route to it and the
NetworkPolicy has no hole for it ([packaging.md](packaging.md)).

### Server push: `api.openWebSocket`

`api` is more than an `HttpClient`: the SDK types it as `PluginApiClient`, which
adds an optional `openWebSocket(path, protocols?)`. It opens a WebSocket to the
same plugin API surface, authenticated as the signed-in user:

```tsx
const { api } = usePluginContext();
if (typeof api.openWebSocket === "function") {
  const ws = api.openWebSocket("/events");
  // → wss://<console>/api/v1/plugins/hello-world/api/events
  ws.onmessage = (event) => refetch();
} else {
  // older console: fall back to polling
}
```

Reach for it when a page would otherwise poll, such as a live board or a status
that changes while someone watches. A `setInterval` against a JSON endpoint is
what plugins wrote before this existed.

- **It is optional.** A console older than AInsel v0.4.0 does not provide it,
  so check `typeof api.openWebSocket === "function"` and keep a fallback.
- **You never see the token.** Browsers cannot set an `Authorization` header on
  a WebSocket, so the console hands the user's token to the hub inside a
  reserved subprotocol, and the hub strips it before proxying. Your own
  `protocols` must not start with `ainsel.bearer.`.
- **The backend side is an ordinary upgrade behind the hub's proxy.** It arrives
  with the same scoped credential and context headers as any other API call
  ([backend.md](backend.md)). Two things differ from a plain HTTP route:
  - The proxy rewrites `Host` to the plugin's address, so a WebSocket library's
    default same-origin check (`Origin` host == `Host`) refuses the upgrade.
    Accept it when the hub's authenticated headers (`X-Ainsel-Credential`,
    `X-Ainsel-Context`, `X-Ainsel-Forwarded-Prefix`) are present, and keep the
    strict check otherwise.
  - The server's `ReadTimeout` / `WriteTimeout` (`cmd/plugin/main.go`) apply to
    the hijacked connection too, so clear the deadlines after the upgrade or the
    socket is cut at the first timeout.

  The memory plugin's `internal/api/dreaming_ws.go` is a working example of
  both.
- **Push small invalidation frames, not data.** A "something changed" message
  that makes the page refetch through `api.get` keeps the authorization
  decision on one path, the one that already checks the caller.

That is also why the page cannot be opened on its own: `make run` serves the
bundle at `/ui/index.js` but has nothing at `/api/v1/plugins/<id>/api/…`, so
standalone the fetch fails and the page renders its error state. Check the JSON
endpoints standalone; look at the page inside the console.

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

In both agent slots `agentName` is the agent's **id** — its resource
`metadata.name`, e.g. `a-5950e4c3` — and not its display name. That is the value
every agent-facing hub route takes (`GET /api/v1/invocations?agent=<id>`, the
`names` of `POST /api/v1/plugin-context/visible`), so it goes straight into a
lookup. The display name is not one: it is editable, not guaranteed unique, and
no API resolves it, so the host does not pass it. When the UI needs to show one,
fetch the agent by id with `hub` and read its `name`. `persona.panel` already
names its identity `personaId` — every identity a slot hands out is a resource
id, whatever the prop is called.

Consoles older than this rule hand `agent.panel` the display name instead, and a
display name resolves nothing. A plugin that has to work on one of those resolves
the value itself: use it as an id if an agent has that id, else as a display name
if exactly one agent has it, else render nothing. The template does not carry that
fallback — it takes the documented contract, so on an older console the greeting
still renders and the last run is simply absent
([open-contracts.md](open-contracts.md)).

**Page components get no props at all** — only slot components receive the
props above. Nothing else is handed to your code: no transcript, no scope
filters, no access to data you have to fetch yourself (see
[backend.md](backend.md)).

A slot with no contributing plugin renders nothing at all — no wrapper element;
plugins contributing to one slot render in plugin-id order. The template fills
`agent.panel` with `HelloAgentPanel({ agentName })`, which sends that id to the
plugin's own API as `?agent=` — the value the hub filters invocations by — and
titles itself with the plugin's own name rather than the id, because an id is
what you look an agent up with, not what you call it. Details:
[backend.md](backend.md).

## States you must handle

Every page and slot renders inside an error boundary the console provides: a
component that throws is logged and replaced by a notice naming your plugin, and
one broken plugin never takes the host page or a sibling plugin down. That
covers the crash, not the ordinary failure — within your component, plan for
every fetch state as data. `ui/src/useHello.ts` is the pattern: a
`loading | unauthorized | error | ok` union — `unauthorized` apart, because the
backend's `401` says the console handed over no signed-in caller, which is not a
backend that cannot be reached — reload when the input changes, and a superseded
request can no longer settle the state — a slow answer for an old agent never
overwrites the current one. Render a compact error inline ("Could not reach
hello-world"); do not throw for a backend that is merely unreachable.
