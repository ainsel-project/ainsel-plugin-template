# Structure

One plugin is one container image, one Go binary that serves everything the
manifest points at. This is the repo as it actually stands (plus `go.mod` /
`go.sum`, `LICENSE`, and the dotfiles — `.editorconfig`, `.gitignore`,
`.dockerignore`):

```
.
├── ainsel-plugin.json        the manifest — source of truth, served verbatim,
│                             embedded in the binary
├── assets.go                 package plugintemplate: go:embed of ainsel-plugin.json
│                             and of ui/dist (exposed as ManifestJSON / UI())
├── cmd/plugin/main.go        startup: parse+validate the embedded manifest, check
│                             its paths against the mounts, read $PORT (8080
│                             default), serve with request timeouts, shut down
│                             gracefully
├── internal/
│   ├── server/server.go      the one mux: GET /ainsel-plugin.json (body as-is),
│   │                         GET /healthz, GET /ui/* (no directory listing),
│   │                         GET /api/hello, /mcp (any method); rejects paths
│   │                         containing "..", 404s everything else, 405s a wrong
│   │                         method on a mounted path
│   ├── server/manifest_routes.go
│   │                         CheckManifestRoutes: the manifest's api.basePath,
│   │                         mcp.path and ui.entry must be the paths above
│   ├── api/hello.go          GET /api/hello — {message, version}; ?agent=<name>
│   │                         → "Hello, <name>!"; hello_test.go covers it
│   ├── mcp/server.go         the MCP endpoint: mcp-go server named by the
│   │                         pluginName const, tool `hello` (annotated read-only),
│   │                         streamable HTTP, stateless
│   └── manifest/manifest.go  the AInsel manifest schema, parser and vocabularies
│                             (vendored from AInsel shared/api/plugin — issue #7);
│                             manifest_test.go pins the shipped manifest
├── ui/
│   ├── package.json          pnpm package `hello-world-ui`; react/react-dom are
│   │                         peer deps
│   ├── vite.config.ts        library build: one ES file dist/index.js, unminified;
│   │                         react, react-dom, react/jsx-runtime,
│   │                         @ainsel/plugin-sdk external
│   ├── src/index.tsx         the module the console imports: exports HelloPage
│   │                         and HelloAgentPanel (components only, no side effects)
│   ├── src/api.ts            fetchHello → GET /plugins/hello-world/api/hello
│   ├── src/useHello.ts       loading/error/ok state for the fetch, reloads on
│   │                         agent change, ignores superseded responses
│   ├── src/HelloPage.tsx     the manifest's page "/"
│   ├── src/HelloAgentPanel.tsx  the `agent.panel` slot (props: { agentName })
│   └── src/*.test.tsx        vitest + testing-library; bundle.test.ts rebuilds
│                             dist and asserts React is not in it
├── ui/dist/                  built bundle, embedded by assets.go; only
│                             .gitkeep is committed
├── chart/
│   ├── Chart.yaml            name = plugin id
│   ├── values.yaml           image.repository, required image.digest, service.port,
│   │                         plugin.{create,disabled,approvedPermissions},
│   │                         networkPolicy.{enabled,hubPodSelector}, resources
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
- **Handlers are plain `http.Handler`s.** Nothing under `internal/api` knows
  the hub exists; the same code runs standalone and behind the hub proxy.
- **The vendored manifest package** is here only because AInsel is not
  published as a Go module yet. Its header names the exact commit it came
  from; swapping it for the real import is
  [issue #7](https://github.com/ainsel-project/ainsel-plugin-template/issues/7).

## What is deliberately not in the tree

- **`internal/hub/`** — the design's standard shape includes a hub API client
  that uses the scoped credential of each request. The credential format and
  forwarded headers are undefined, so the package does not exist here:
  [issue #1](https://github.com/ainsel-project/ainsel-plugin-template/issues/1).
- **SDK usage in the UI** — `@ainsel/plugin-sdk` is external and untouched,
  because how the console shares it is undefined:
  [issue #2](https://github.com/ainsel-project/ainsel-plugin-template/issues/2).

The full list of such gaps is [open-contracts.md](open-contracts.md).
