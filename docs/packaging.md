# Packaging: the Helm chart

The plugin ships as one OCI artifact — the image — plus this chart. The admin
installs the chart; that *is* the install action, because AInsel never deploys
plugin workloads itself. The chart deploys the workload **and registers it**
by rendering the `Plugin` resource.

## Values that matter

```yaml
global:
  imageRegistry: ghcr.io/ainsel-project   # prefixed to image.repository
image:
  repository: ainsel-plugin-template
  digest: ""            # required — the chart refuses to render without it
service:
  port: 8080
hub:
  url: http://hub:8080   # $HUB_URL in the pod; empty = hub calls off
plugin:
  create: true          # render the Plugin CR; set false if GitOps owns it
  disabled: false
  approvedPermissions: []   # grant at install instead of admin approval
  groupAccess: []       # groups the background identity may act for
networkPolicy:
  enabled: true
  allowFrom:          # pods allowed onto the service port
    - app.kubernetes.io/component: hub
    - app.kubernetes.io/component: event-gateway-operator
```

## The image reference: registry + repository

The image is `<global.imageRegistry>/<image.repository>@<image.digest>`, the
same convention as AInsel's own chart (its `ainsel.image` helper), so a mirror,
an air-gapped cluster or a fork's own registry is **one value**:

```bash
--set global.imageRegistry=registry.internal:5000
```

The rule (`hello-world.imageRepository` in `chart/templates/_helpers.tpl`,
pinned by `chart/tests/render_test.sh`):

- A repository whose first path segment looks like a registry host — it contains
  `.` or `:`, or is `localhost` — is used **verbatim**. `--set
  image.repository=ghcr.io/<org>/<image>` keeps working unchanged.
- A repository that already starts with `<imageRegistry>/` is not prefixed twice.
- `global.imageRegistry: ""` renders the repository as-is (a plain Docker Hub
  `org/image`).

The Deployment and the `Plugin` resource both render through that helper, so
the image AInsel verifies is always the image that runs.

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
  overridden; `HUB_URL` from `hub.url` — the address the plugin calls the hub
  back on ([backend.md](backend.md)); liveness and readiness probe `/healthz`;
  `runAsNonRoot` with the distroless nonroot uid pinned (`runAsUser`/`runAsGroup:
  65532` — the image's `USER` is a name, which the kubelet cannot verify as
  non-root), `readOnlyRootFilesystem: true`, `allowPrivilegeEscalation:
  false`, `seccompProfile: RuntimeDefault`, all capabilities dropped — the
  distroless image writes nothing, so it runs strict. One replica; raise it per
  install.

  For the 1.2 caller-context contract the Deployment also mounts the existing
  `ainsel-plugin-<id>-key` Secret at `/etc/ainsel/plugin-key` (read-only), if
  that Secret exists. The verifier reads `current` and `previous` on every
  request so key rotation does not require a pod restart; each key is at least
  32 bytes. The chart does not generate or replace the key material.

  The pod template carries **`ainsel.io/plugin: "true"`**, the label AInsel
  selects plugin pods by — its own NetworkPolicy admits the hub and its operator
  to pods with that label, so a pod without it gets no traffic at all. It is a
  pod label only, never a selector label: a Deployment's selector cannot change
  after it exists, so a label that a platform policy matches has to stay out of
  it.
- **Service** — the port the `Plugin` resource names in `spec.service`.
- **NetworkPolicy** — ingress only from pods matching one of the
  `networkPolicy.allowFrom` label sets, only on the service port. The two
  defaults are the label sets AInsel uses to reach a plugin: the hub
  (`app.kubernetes.io/component: hub`), through which every browser and
  agent request arrives, and the event-gateway operator
  (`app.kubernetes.io/component: event-gateway-operator`), which
  fetches `/ainsel-plugin.json` from the pod directly — deny it and the plugin
  never becomes Ready. Each entry renders as its own peer, because peers are
  OR'd and merging them would AND the labels and admit neither. The rule they
  encode: *the hub is the plugin's only client*. The browser and agents reach
  the plugin through the hub proxy; any other pod talking to the plugin directly
  would bypass the hub's authentication, permission checks and group filtering.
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
      repository: ghcr.io/ainsel-project/ainsel-plugin-template   # registry + repository
      digest: sha256:…       # required
    disabled: false
    approvedPermissions: []  # omitted when empty
    groupAccess: []          # omitted when empty
  ```

  `metadata.name` must be the manifest `id` — AInsel keys a plugin by its id
  (it also prefixes the MCP tool names). That is why `_helpers.tpl` hardcodes
  the id (`hello-world.pluginId`): Helm cannot read `ainsel-plugin.json`, so
  renaming the plugin means renaming it in both places
  ([getting-started.md](getting-started.md)).

  `spec.groupAccess` (`plugin.groupAccess`) is which group ids the plugin's
  **background** identity — the one with no user behind the call — may act for.
  It is the only way that identity gets a group at all: the credential the hub
  mints for it carries exactly these groups, and nothing an admin never granted.
  Leave it empty and grant it per install when there is background work to do —
  at install with `--set plugin.groupAccess[0]=<group-id>`, or later with AInsel's
  `set_plugin_group_access` tool. Platform-admin bypass never applies to a plugin
  identity.

## Testing the chart

```bash
make chart-lint   # bash chart/tests/render_test.sh
```

It pins that the render fails without a digest, and that with one it produces
the `Plugin` named `hello-world` with that digest and the image pinned to it:

```bash
helm template t ./chart --set \
  image.digest=sha256:7f3c1a9e4b2d856f0a1c3e5d7b9f13579ace02468bdf13579ace02468bdf1357
```

The digest in the test is a real-length one on purpose: the `Plugin` CRD's
pattern is `^sha256:[a-f0-9]{64}$`, so a short stub renders a resource the API
server would refuse — and a render test that passes on a resource that cannot be
created proves nothing.

Add a case whenever you add a value — the names in this chart have exactly one
chance to be consistent.

## Install

```bash
helm install <plugin-id> ./chart -n ainsel \
  --set image.repository=<repository> \
  --set image.digest=<sha256:…>
```

Full walkthrough, including permissions approval:
[getting-started.md](getting-started.md).

## Uninstall: what goes, what stays

There are two uninstalls, and they remove different things — which matters most
when the second one happens without the first.

`helm uninstall <release>` removes what this chart made: the Deployment, the
Service, the NetworkPolicy and the `Plugin` resource. That is the whole of it, and
it is symmetric with the install.

An uninstall done on the AInsel side — `DELETE /api/v1/plugins/<id>`, or the
`uninstall_plugin` tool — is the one with a rule worth knowing, because the chart
is not involved: it deletes **only the `Plugin` resource**, plus the two sets of
records the plugin was the author of:

- the `plugin-<id>` MCP registry row, so agents stop being offered a tool whose
  endpoint is on its way out;
- the plugin's skill rows (`hello-world-hello` and its siblings), which the hub
  stored from the manifest and nobody else can edit.

What stays, deliberately:

- **the Deployment and the Service** — you deployed them, you delete them; an
  admin removing a registration from the console is not in the business of
  deleting workloads they did not create;
- **every resource the plugin created through the platform API** — the agents,
  triggers, connectors, personas, skills and MCP servers its credential made stay
  in place and keep working.

The reasoning is on both sides: an agent a plugin made should not stop running
because the plugin was removed, and an admin who uninstalls should not get a
cascade they did not ask for. The cost is yours to handle: **your plugin is not
the lifecycle owner of what it made.** Give what you create a tag, a label or a
naming convention that identifies it as yours, and say in your own docs how to
clean it up — the platform will not do it for you, and `helm uninstall` will not
either unless the chart is what created those objects.
