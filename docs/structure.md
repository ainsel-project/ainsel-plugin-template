# Structure

One plugin is one container image, one Go binary that serves everything the
manifest points at. This is the repo as it actually stands (plus `go.mod` /
`go.sum`, `LICENSE`, and the dotfiles — `.editorconfig`, `.gitignore`,
`.dockerignore`):

```
.
├── ainsel-plugin.json        the manifest — source of truth, served verbatim,
│                             embedded in the binary
├── assets.go                 package plugintemplate: go:embed of ainsel-plugin.json,
│                             of ui/dist and of skills/ (exposed as ManifestJSON /
│                             UI() / Skills())
├── skills/hello/SKILL.md     the skill the manifest declares, fetched by the hub
│                             and stored as the row `hello-world-hello`
├── cmd/plugin/main.go        startup: parse+validate the embedded manifest, check
│                             its paths against the mounts, read $PORT (8080
│                             default) and $HUB_URL (empty = no hub), serve with
│                             request timeouts, shut down gracefully
├── internal/
│   ├── server/server.go      the one mux: GET /ainsel-plugin.json (body as-is),
│   │                         GET /healthz, GET /ui/* and GET /skills/* (no
│   │                         directory listing), GET /api/hello, GET/PUT
│   │                         /api/settings (when a store is configured), /mcp
│   │                         (any method); rejects paths containing "..", 404s
│   │                         everything else, 405s a wrong method on a mounted
│   │                         path
│   ├── server/manifest_routes.go
│   │                         CheckManifestRoutes: the manifest's api.basePath,
│   │                         mcp.path, ui.entry and every skills[].path must be
│   │                         paths the server above actually serves
│   ├── api/hello.go          GET /api/hello — {message, version} plus caller and
│   │                         lastInvocation when there is a caller to report, and
│   │                         401 {"error":"missing credential"} when the request
│   │                         carries none; ?agent=<id> → "Hello, <id>!";
│   │                         hello_test.go covers it
│   ├── api/settings.go       GET/PUT /api/settings — the managed-agents settings
│   │                         surface: always the full (role, field) set, batched
│   │                         edits all-or-nothing with field-level refusal;
│   │                         401 without a credential, 403 without an admin
│   │                         caller; settings_test.go covers it
│   ├── settings/settings.go  the settings store: one row per (role, field) with
│   │                         the dirty flag and default_version that make an
│   │                         upgrade adopt new defaults for un-edited fields and
│   │                         keep edited ones (the winner rule); in memory —
│   │                         a real plugin persists it (docs/managed-agents.md)
│   ├── hub/caller.go         the caller the hub forwards in X-Ainsel-Context and
│   │                         the invocation id it forwards in
│   │                         X-Ainsel-Invocation-Id: decode (a bad value is "no
│   │                         caller"/"no id", never an error), plus the context
│   │                         staging the MCP transport uses
│   ├── hub/client.go         calls the hub with the request's credential at
│   │                         $HUB_URL; no client at all when HUB_URL is empty
│   ├── mcp/server.go         the MCP endpoint: mcp-go server named by the
│   │                         pluginName const, tool `hello` (annotated read-only,
│   │                         audience `both` in the manifest), streamable HTTP,
│   │                         stateless; caller and invocation id read off the
│   │                         request and staged on the tool call's context
├── ui/
│   ├── package.json          pnpm package `hello-world-ui`; react/react-dom are
│   │                         peer deps
│   ├── vite.config.ts        library build: one ES file dist/index.js, unminified;
│   │                         all five import-map specifiers external: react,
│   │                         react-dom, react-dom/client, react/jsx-runtime,
│   │                         @ainsel/plugin-sdk
│   ├── src/index.tsx         the module the console imports: exports HelloPage
│   │                         and HelloAgentPanel (components only, no side effects)
│   ├── src/api.ts            the call to the plugin's own backend, on the SDK's
│   │                         `api` client (types mirror the Go handlers)
│   ├── src/useHello.ts       loading/error/ok state for the fetch, reloads on
│   │                         agent change, ignores superseded responses
│   ├── src/HelloPage.tsx     the manifest's page "/"
│   ├── src/HelloAgentPanel.tsx  the `agent.panel` slot (props: { agentName } —
│   │                         the agent's id, not its display name)
│   └── src/*.test.tsx        vitest + testing-library; bundle.test.ts rebuilds
│                             dist and asserts React is not in it
├── ui/dist/                  built bundle, embedded by assets.go; only
│                             .gitkeep is committed
├── chart/
│   ├── Chart.yaml            name = plugin id
│   ├── values.yaml           image.repository, required image.digest, service.port,
│   │                         hub.url, plugin.{create,disabled,approvedPermissions,
│   │                         groupAccess}, networkPolicy.{enabled,allowFrom}, resources
│   ├── templates/            _helpers.tpl (pluginId, names, labels),
│   │                         deployment.yaml, service.yaml, networkpolicy.yaml,
│   │                         plugin.yaml (the ainsel.dev/v1alpha1 Plugin CR)
│   └── tests/render_test.sh  the chart's rule: refuses to render without a digest
├── Dockerfile                3 stages: UI build → static Go build (bundle
│                             embedded) → distroless nonroot
├── Makefile                  test · ui · build · image · chart-lint · run
├── .github/workflows/
│   ├── ci.yml                vet, go tests, UI build + tests, chart tests, image build
│   └── release.yml           tag v* → image by digest, cosign keyless, chart push
└── docs/
    ├── design/               the two design documents this template implements
    ├── plans/                the implementation plan, task by task
    └── *.md                  the author documentation you are reading
```

## Context the tree carries

- **The manifest is the source of truth.** It is embedded (`assets.go`) and
  served byte-for-byte, so the binary can never answer with a manifest that
  differs from the repo's. `cmd/plugin/main.go` parses it again at startup and
  refuses to start if it is invalid — or if the paths it declares are not the
  paths `internal/server` mounts (`CheckManifestRoutes`: the hub routes by the
  manifest, so a rename on one side only means a plugin that is Ready and
  unreachable) — and takes its version from it, so the manifest,
  `GET /api/hello` and the MCP endpoint always report the same one.
- **Handlers stay hub-agnostic.** Nothing under `internal/api` assumes a hub is
  in front of it: the same code runs standalone and behind the hub proxy,
  because the hub's headers are read as optional input (`hub.CallerFromRequest`
  says whether there was a caller) and the hub client is nil when `HUB_URL` is
  empty. A route that cannot answer without a hub is a bug in this template.
- **The manifest parser is AInsel's own package.** The template imports
  `pluginapi "github.com/ainsel-project/ainsel/shared/api/plugin"` — the same
  code the hub validates a manifest with, pinned in `go.mod` to an AInsel
  commit, so a rule change arrives as a dependency bump instead of a silent
  drift. One note: the `shared/api` module declares `k8s.io/api` and
  `k8s.io/apimachinery` in its `go.mod` (other packages in it need them);
  the `plugin` package itself is standard-library-only, so nothing Kubernetes
  is ever linked into the plugin binary.

## What is deliberately not in the tree

- **A background-credential client** — the hub will mint one for work with no
  user behind the call, from the plugin's own pod, good for five minutes; the
  hello-world has no background work, so `internal/hub/` only carries the
  per-request client ([backend.md](backend.md)).
- **A cost figure for a run** — the per-run cost a plugin can reach goes back 7
  days at most, and only per event: one event that dispatched several runs
  carries one cost figure for all of them. hello-world shows no cost rather
  than a window it cannot name:
  [issue #11](https://github.com/ainsel-project/ainsel-plugin-template/issues/11).

The full list of such gaps is [open-contracts.md](open-contracts.md), and the
contract they are measured against is AInsel's own
[plugin reference](https://github.com/ainsel-project/ainsel/blob/main/docs/plugin-reference.md)
and [author guide](https://github.com/ainsel-project/ainsel/blob/main/docs/writing-a-plugin.md).
