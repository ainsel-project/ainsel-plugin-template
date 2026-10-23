# Pre-release checklist

Run through this before pushing a `v*` tag. Every item is a command you can
run, in the order it pays off.

## Version and identity

- [ ] `ainsel-plugin.json` → `version` is the version you are about to tag
      (the hub shows it; `GET /api/hello` and the MCP endpoint report it).
- [ ] The plugin id agrees everywhere: manifest `id` = `_helpers.tpl`
      `pluginId` = `Chart.yaml` `name`, and matches `^[a-z][a-z0-9-]{0,29}[a-z0-9]$`.
- [ ] The two copies of the display name match: manifest `displayName` =
      `chart/templates/plugin.yaml` `displayName` (the `Plugin` CR is what the
      console lists before the plugin has been reached).
- [ ] `image.repository` in `chart/values.yaml`, `IMAGE` in the `Makefile` and
      in `.github/workflows/release.yml`, and the CI tag in
      `.github/workflows/ci.yml` all name the same image.

## Gates

- [ ] `make test` — Go tests and UI tests green.
- [ ] `go vet ./...` clean (CI runs it).
- [ ] `make ui && pnpm -C ui test` after a real build — `bundle.test.ts`
      rebuilds `dist/index.js` and asserts the exports and that React is not
      inside the bundle.
- [ ] `make chart-lint` — render tests pass (no digest must fail; with a
      digest, names and image must pin).
- [ ] `make build && ./bin/plugin` starts and serves — startup manifest
      validation and the manifest/mount route check are your first gate; then:
      `curl -s localhost:8080/ainsel-plugin.json | jq .id` and
      `curl -s "localhost:8080/api/hello?agent=builder"`.
- [ ] `make image` — the three-stage Docker build succeeds from a clean
      checkout (it builds the UI itself; CI does the same).

## Manifest and chart

- [ ] Manifest still validates against the closed vocabularies
      ([manifest.md](manifest.md)) — unknown fields and unknown
      permissions/slots are rejected, so check after any edit.
- [ ] `permissions` is still the smallest set that works; drop anything you
      stopped using. A widened set means re-approval by an admin.
- [ ] The manifest `ui.slots` component names and every `ui.pages[].component`
      still match actual exports of `ui/src/index.tsx` — the console reads those
      names off the module and a missing one is a failed render.
- [ ] `plugin.groupAccess` is still the smallest set the plugin's background work
      needs, and `hub.url` still points at the hub Service in the namespace
      plugins are installed in.

## Release

- [ ] Tag pushed → the release run is green.
- [ ] Take the digest from the job summary; verify the signature with cosign
      ([release.md](release.md)).
- [ ] Install somewhere with the digest — `helm install … --set
      image.digest=…` — approve the permissions
      (`approve_plugin_permissions`) and confirm the plugin reads as Ready via
      `get_plugin`.
- [ ] Deployments name the image as `repository@digest`, never a tag.

The full flow with commands: [getting-started.md](getting-started.md).
