# Getting started

Copy this repo, rename the places listed below, run the smoke check standalone,
then run AInsel's dev loop against a dev install.

## 1. Copy the repo

Create your repository from this one (GitHub's *Use this template*, or clone
and swap the remote). Then rename everything that still says `hello-world` or
`ainsel-plugin-template`. The plugin id is the name of the whole thing: pick
a lowercase slug matching `^[a-z][a-z0-9-]{0,29}[a-z0-9]$` — 2 to 31
characters, and it may not end in `-` (it must stay that shape — it is a URL
segment, the `Plugin` resource name, the prefix of your CSS classes and of your
skill ids, and the prefix of your operator tool names).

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
| UI API path | `ui/src/testing/sdk.tsx` → the mounted path `/api/v1/plugins/hello-world/api/hello` in a comment; the code and the paths asserted in `ui/src/useHello.test.tsx` name only the relative `/hello`, since the console's client supplies the prefix |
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

Standalone is not where the plugin is used — it is the fast check that the
manifest, the UI bundle and the MCP routes are all there. In another terminal:

```bash
curl -s localhost:8080/ainsel-plugin.json | jq .   # the shipped manifest
curl -s localhost:8080/healthz                     # ok
curl -s localhost:8080/skills/hello/SKILL.md       # the document the hub fetches
curl -sI localhost:8080/ui/index.js                # the built ES module
curl -s -X POST localhost:8080/mcp \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'
```

The MCP call needs no header at all, and that is deliberate: the hub lists a
plugin's tools with its own background identity, so a `/mcp` that demanded
something of the caller would take the plugin's tools out of every list
([mcp.md](mcp.md)).

`/api/hello` is the one route that refuses to answer here:

```bash
curl -s "localhost:8080/api/hello?agent=builder"
# {"error":"missing credential"}, with status 401
```

That is the platform's rule rather than a broken route: the route answers a
question about the caller, and the caller's identity arrives in
`X-Ainsel-Credential` — which only the hub writes. Answering that question as
the plugin's own identity is the one reply that must never be given
([backend.md](backend.md)). Put the header on by hand and the route works —
nothing here verifies it, only the hub does:

```bash
curl -s -H 'X-Ainsel-Credential: ainselp_dev' "localhost:8080/api/hello?agent=builder"
# {"message":"Hello, builder!","version":"0.1.0"}
```

What you check here is the JSON, not the page: the page renders only inside the
AInsel console, which loads the bundle through the hub proxy and puts the API at
`/api/v1/plugins/<id>/api/…`. Run on its own, the plugin has nothing at that
prefix, the page's fetch fails and it shows its error state — expected, not a
broken bundle ([ui.md](ui.md)). With no hub either (`HUB_URL` empty) there is
nobody to ask about the named agent, so the reply carries no `lastInvocation`:
every route still answers, with less to say.

The MCP endpoint speaks streamable HTTP on `/mcp`;
`internal/mcp/server_test.go` shows full request/response examples.

## 3. The dev loop

The loop that shows your plugin in the console is AInsel's: a dev install of the
platform that takes unsigned images, an image you build and push, and a chart
that registers what it deployed. AInsel's
[author guide](https://github.com/ainsel-project/ainsel/blob/main/docs/writing-a-plugin.md#the-development-loop)
states the same loop; this is the template's side of it.

**1. A dev AInsel that accepts an unsigned image.** Signature verification is a
platform setting, in AInsel's own values — not a value of this chart:

```yaml
# values-dev.yaml — AInsel's values, not the plugin's
plugins:
  requireSignature: false   # an unsigned image is accepted; a present
                            # signature must still verify
```

For any install that is not yours this stays on and the signing identity is
trusted instead, which is what the template's release workflow produces
([release.md](release.md)).

**2. Build and push the image, and take the digest.** Not the tag:
registration wants `sha256:` plus 64 hex characters, and a tag could be
repointed after signing.

```bash
docker build -t <registry>/<your-image>:dev .
docker push <registry>/<your-image>:dev
digest=$(docker inspect --format '{{index .RepoDigests 0}}' <registry>/<your-image>:dev | cut -d@ -f2)
```

**3. Deploy it into AInsel's namespace.** The chart renders the Deployment, the
Service, the NetworkPolicy *and* the `Plugin` CR, so deploying and registering
are one step — which is what makes a rebuild loop short. There is no "update the
image" endpoint on the API: you change the `Plugin` resource, and this chart
owns it, so `helm upgrade` is the change.

```bash
helm upgrade --install <plugin-id> ./chart -n ainsel \
  --set image.repository=<registry>/<your-image> \
  --set image.digest="$digest"
```

The pods are labelled `ainsel.io/plugin: "true"`, which is what AInsel's own
NetworkPolicy admits to the hub, and the operator only routes to pod endpoints
running the registered digest ([packaging.md](packaging.md)). `plugin.create:
false` is for the case where something else (GitOps) owns the `Plugin` resource;
AInsel can also register a workload you deployed yourself, with `install_plugin`
or `POST /api/v1/plugins`.

**4. Approve the permissions the manifest declares.** Nothing a plugin asked for
is effective until an admin approves exactly the declared set. Either grant them
at install — the command above with one more `--set`:

```bash
  --set plugin.approvedPermissions[0]=invocations:read
```

or approve them afterwards through AInsel's MCP server as an admin with
`approve_plugin_permissions`. A widened set on upgrade leaves the plugin
not-Ready (`PermissionsPending`) until the new set is re-approved — approval is
all-or-nothing against what the manifest declares now.

**5. Watch it go Ready.** The event-gateway operator fetches
`GET /ainsel-plugin.json` from a verified endpoint every 60 s and puts the whole
story on one condition:

```bash
kubectl get plugin <plugin-id>    # the Ready column names the reason
kubectl describe plugin <plugin-id>
```

The reason is the diagnosis: `PermissionsPending` means step 4 did not happen
and the message names what is outstanding; `NoVerifiedEndpoints` means no pod is
running the registered digest; `Unreachable` means the service did not answer in
5 s; `InvalidManifest` names every field of the served manifest that is wrong —
including an `id` that is not the `Plugin` name; `Incompatible` means `pluginApi`
is newer than the host's. The full order and what to do about each:
AInsel's
[plugin reference](https://github.com/ainsel-project/ainsel/blob/main/docs/plugin-reference.md#plugin-status-reasons).

Then use it: the page at `/p/<plugin-id>`, the slot on an agent's page, and the
tool — `hello_world_hello` for an operator on AInsel's MCP server, plain `hello`
for an agent ([mcp.md](mcp.md)). Check with `list_plugins` / `get_plugin`.

Notes for a dev install:

- Signed images are the normal path, not a dev extra: AInsel verifies cosign
  keyless signatures, and what it trusts is configured in AInsel's own values —
  leave `plugins.requireSignature` at its default of `true` outside a dev
  install and name the workflow identity that signs your releases:

  ```yaml
  plugins:
    signing:
      keyless:
        - issuer: https://token.actions.githubusercontent.com
          subjectRegExp: ^https://github.com/<org>/<repo>/\.github/workflows/release\.yml@refs/tags/v.*$
  ```

  An unsigned image is what gets rejected, so release through the template's
  workflow and trust the identity
  ([release.md](release.md)).
- `hub.url` (rendered into the pod's `HUB_URL`) is how the plugin reaches the
  hub to answer a caller's question; it defaults to the hub's Service in
  AInsel's namespace, where plugins are installed, and empty disables those
  calls ([backend.md](backend.md)).
- With no user behind a call there is no forwarded credential; the plugin mints
  one for its own background identity, and that identity can only act for the
  groups in `plugin.groupAccess` (`spec.groupAccess` on the `Plugin` resource).
  Grant the smallest set, at install or later through AInsel's
  `set_plugin_group_access` tool ([packaging.md](packaging.md)).
- The page, the slot and the caller context work in the console, and so does the
  tool: the hub lists it and calls it, with the audience from the manifest
  deciding who may reach it ([mcp.md](mcp.md)). The page is built on AInsel's SDK
  — `@ainsel/plugin-sdk`, a dev dependency, whose minor has to equal the
  manifest's `pluginApi` (`^1.1` ↔ `"1.1"`, and AInsel 0.3.0 and later host
  `1.1`) — so it renders the console's primitives and reaches its own backend
  through the SDK's client ([ui.md](ui.md)).

Uninstall is the other half of the loop: `helm uninstall` removes what this chart
made, an AInsel-side uninstall removes the `Plugin` CR, the `plugin-<id>`
registry row and the plugin's skill rows — and leaves everything the plugin
created through the API running ([packaging.md](packaging.md)).

## Where to read next

[structure.md](structure.md) for what lives where, then
[manifest.md](manifest.md), [ui.md](ui.md), [backend.md](backend.md),
[mcp.md](mcp.md), [packaging.md](packaging.md), [release.md](release.md) —
and [checklist.md](checklist.md) before your first tag.
