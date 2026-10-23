# Packaging: the Helm chart

The plugin ships as one OCI artifact — the image — plus this chart. The admin
installs the chart; that *is* the install action, because AInsel never deploys
plugin workloads itself. The chart deploys the workload **and registers it**
by rendering the `Plugin` resource.

## Values that matter

```yaml
image:
  repository: ghcr.io/ainsel-project/ainsel-plugin-template
  digest: ""            # required — the chart refuses to render without it
service:
  port: 8080
plugin:
  create: true          # render the Plugin CR; set false if GitOps owns it
  disabled: false
  approvedPermissions: []   # grant at install instead of admin approval
networkPolicy:
  enabled: true
  allowFrom:          # pods allowed onto the service port
    - app.kubernetes.io/component: hub-backend
    - app.kubernetes.io/component: k8s-event-source-gateway-operator
```

## Digest pinning: the chart's one hard rule

`image.digest` is `required` in the templates, and
`chart/tests/render_test.sh` pins it: `helm template` without a digest must
fail with `image.digest is required`.

Why so strict: a rendering with an empty digest would produce
`repo@` — no image, or a mutable tag. AInsel identifies what it trusts by
digest: the `Plugin` resource carries `spec.image.digest`, the controller
verifies that digest, and the hub only forwards traffic to pods whose running
container image digest matches it. A pod running anything else gets no
traffic. Digest pinning is what binds a signature to what actually runs — a
tag could be repointed after signing. So deployments always name
`repository@digest`; the release job prints exactly that string
([release.md](release.md)).

## What the chart renders

- **Deployment** — image `{{ repository }}@{{ digest }}`, `PORT` and the
  container port both rendered from `.Values.service.port` — the same value the
  Service and the NetworkPolicy use, so nothing drifts when the port is
  overridden; liveness and readiness probe `/healthz`; `runAsNonRoot`,
  `readOnlyRootFilesystem: true`, `allowPrivilegeEscalation: false`,
  `seccompProfile: RuntimeDefault`, all capabilities dropped — the distroless
  image writes nothing, so it runs strict. One replica; raise it per install.
- **Service** — the port the `Plugin` resource names in `spec.service`.
- **NetworkPolicy** — ingress only from pods matching one of the
  `networkPolicy.allowFrom` label sets, only on the service port. The rule it
  encodes: *the hub is the plugin's only client* — plus the event-gateway
  operator, which reads the manifest. The browser and agents reach the plugin
  through the hub proxy; any other pod talking to the plugin directly would
  bypass the hub's authentication, permission checks and group filtering.
  Default-deny the rest.
- **Plugin resource** (`ainsel.dev/v1alpha1`) — the registration:

  ```yaml
  metadata:
    name: hello-world        # the plugin id, NOT the release name
  spec:
    displayName: Hello World
    service:
      name: <fullname>       # the Service this chart creates
      port: 8080
    image:
      repository: ghcr.io/ainsel-project/ainsel-plugin-template
      digest: sha256:…       # required
    disabled: false
    approvedPermissions: []  # omitted when empty
  ```

  `metadata.name` must be the manifest `id` — AInsel keys a plugin by its id
  (it also prefixes the MCP tool names). That is why `_helpers.tpl` hardcodes
  the id (`hello-world.pluginId`): Helm cannot read `ainsel-plugin.json`, so
  renaming the plugin means renaming it in both places
  ([getting-started.md](getting-started.md)).

  The CR also supports optional `spec.groupAccess` — which groups the plugin's
  background service identity (no user behind the call) may read. The chart
  leaves it off; an admin grants it, e.g. with AInsel's
  `set_plugin_group_access` tool. Platform-admin bypass never applies to a
  plugin identity.

## Testing the chart

```bash
make chart-lint   # bash chart/tests/render_test.sh
```

It pins that the render fails without a digest, that with `--set
image.digest=sha256:abc` it produces the `Plugin` named `hello-world` with
that digest and the image `…@sha256:abc`, and that the names agree across the
objects (`spec.service.name` is the Service that exists). Add a case whenever
you add a value — the names in this chart have exactly one chance to be
consistent.

## Install

```bash
helm install <plugin-id> ./chart -n ainsel \
  --set image.repository=<repository> \
  --set image.digest=<sha256:…>
```

Full walkthrough, including permissions approval:
[getting-started.md](getting-started.md). Uninstall removes the objects this
chart made — including the registration; anything the plugin *created through
the API* (agents, connectors, triggers…) stays, by design.
