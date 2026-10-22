# Getting started

Copy this repo, rename the places listed below, run the plugin standalone,
then deploy it into a dev AInsel.

## 1. Copy the repo

Create your repository from this one (GitHub's *Use this template*, or clone
and swap the remote). Then rename everything that still says `hello-world` or
`ainsel-plugin-template`. The plugin id is the name of the whole thing: pick
a lowercase slug matching `^[a-z][a-z0-9-]{1,30}$` (it must stay that shape —
it is a URL segment, the `Plugin` resource name, and the prefix of your MCP
tool names).

| What | Where |
|---|---|
| Plugin id | `ainsel-plugin.json` → `id` (and rewrite `description`) |
| Display name — two words with a space, so neither id grep below finds it | `ainsel-plugin.json` → `displayName`, and the string that has to match it: `chart/templates/plugin.yaml` → `displayName: Hello World` (the console lists the plugin from the `Plugin` CR before it has been reached, so a missed rename ships the template's name) |
| Plugin id in the chart, incl. the `Plugin` CR's `metadata.name` | `chart/templates/_helpers.tpl`: the value of `hello-world.pluginId` and the five `hello-world.*` define names, plus the `include "hello-world.*"` calls in `deployment.yaml`, `service.yaml`, `networkpolicy.yaml`, `plugin.yaml` |
| Chart name | `chart/Chart.yaml` → `name` and `description` |
| Chart comment naming the plugin | `chart/values.yaml` → the header line (`Default values for the hello-world plugin chart`) |
| Chart render-test expectations | `chart/tests/render_test.sh` |
| Go module path | `go.mod` → `module`, and the import paths in `assets.go`, `cmd/plugin/main.go` and every file under `internal/` |
| MCP server identity | `internal/mcp/server.go` → the `pluginName` constant |
| UI API base path | `ui/src/api.ts` → `/plugins/hello-world/api/hello`, the same path in the `ui/src/useHello.ts` comment, and the paths asserted in `ui/src/useHello.test.tsx` and `ui/src/HelloAgentPanel.test.tsx` |
| UI package name | `ui/package.json` → `name` |
| Greeting text and its test expectations | `internal/api/hello.go(_test.go)`, `internal/mcp/server.go(_test.go)`, `internal/server/server_test.go`, `internal/manifest/manifest_test.go`, `ui/src/HelloPage.tsx`, `ui/src/HelloAgentPanel.tsx(.test.tsx)` |
| README (rewrite it for your plugin) | `README.md` |
| Image name (a different string — grep for it separately) | `chart/values.yaml` → `image.repository`, `Makefile` → `IMAGE ?=`, `.github/workflows/release.yml` → `IMAGE`, `.github/workflows/ci.yml` → the CI image tag |

Then check nothing was missed:

```bash
grep -rn hello-world \
  --exclude-dir=node_modules --exclude-dir=.git --exclude-dir=.superpowers .
grep -rn ainsel-plugin-template \
  --exclude-dir=node_modules --exclude-dir=.git --exclude-dir=.superpowers .
grep -rn "Hello World" \
  --exclude-dir=node_modules --exclude-dir=.git --exclude-dir=.superpowers .
```

The third one is not decoration: `displayName` is two words with a space, so it
matches neither id pattern, and `chart/templates/plugin.yaml` carries a copy of
it that no other grep reaches.

Rebuild first (`make ui && make build`, or delete `ui/dist/index.js` and
`bin/`), so no stale build artifact carries the old strings. Then all three
greps must come back empty everywhere outside `docs/`. Inside `docs/` the hits
that remain are files talking *about* the template: the design and plan records
are historical (leave them), and the author docs you are reading you will
rewrite as you adapt the template to your plugin.

## 2. Run it standalone

From a clean checkout:

```bash
make test      # go test ./... + vitest (the bundle test builds the UI itself)
make build     # pnpm install + UI build + go build -o bin/plugin
make run       # go run ./cmd/plugin — listens on :8080 (override with PORT)
```

In another terminal:

```bash
curl -s localhost:8080/ainsel-plugin.json | jq .   # the shipped manifest
curl -s localhost:8080/healthz                     # ok
curl -s "localhost:8080/api/hello?agent=builder"   # {"message":"Hello, builder!","version":"0.1.0"}
curl -sI localhost:8080/ui/index.js                # the built ES module
```

What you check here is the JSON, not the page: the page renders only inside the
AInsel console, which loads the bundle through the hub proxy and puts the API at
`/plugins/<id>/api/…`. Run on its own, the plugin has nothing at that prefix, the
page's fetch fails and it shows its error state — expected, not a broken bundle
([ui.md](ui.md)).

The MCP endpoint speaks streamable HTTP on `/mcp`;
`internal/mcp/server_test.go` shows full request/response examples.

## 3. Deploy into a dev AInsel

The chart refuses to render without an image digest, because the `Plugin`
resource pins by digest (see [packaging.md](packaging.md)). Build
and push your image, then take the digest of what you pushed:

```bash
docker build -t <registry>/<your-image>:dev .
docker push <registry>/<your-image>:dev
digest=$(docker inspect --format '{{index .RepoDigests 0}}' <registry>/<your-image>:dev | cut -d@ -f2)

helm install <plugin-id> ./chart -n ainsel \
  --set image.repository=<registry>/<your-image> \
  --set image.digest="$digest"
```

The chart also renders the `Plugin` resource (`plugin.create: true` by
default), which is the install action itself — AInsel never deploys plugin
workloads.

A plugin starts disabled until its declared permissions are approved. Either
grant them at install time — the command above with one more `--set`:

```bash
helm install <plugin-id> ./chart -n ainsel \
  --set image.repository=<registry>/<your-image> \
  --set image.digest="$digest" \
  --set plugin.approvedPermissions[0]=invocations:read
```

or approve them afterwards through AInsel's MCP server as an admin with
`approve_plugin_permissions`. Check the result with `list_plugins` /
`get_plugin`.

Notes for a dev install:

- Until AInsel trusts keyless signatures from GitHub Actions
  ([issue #6](https://github.com/ainsel-project/ainsel-plugin-template/issues/6)),
  a dev AInsel must run with its `plugins.requireSignature` setting turned
  off, or the reconciler rejects the unsigned image.
- Today the phase-1 reconciler fetches and validates the manifest and marks
  the resource Ready. The page and slot appear in the console with phase 4/5
  (proxy, console runtime) and the MCP tool in the tool list with phase 6.
- The local development loop against a running dev AInsel (hot reload, what
  to expect at each step) is not a defined contract yet —
  [issue #5](https://github.com/ainsel-project/ainsel-plugin-template/issues/5).

## Where to read next

[structure.md](structure.md) for what lives where, then
[manifest.md](manifest.md), [ui.md](ui.md), [backend.md](backend.md),
[mcp.md](mcp.md), [packaging.md](packaging.md), [release.md](release.md) —
and [checklist.md](checklist.md) before your first tag.
