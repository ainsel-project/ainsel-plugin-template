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
- [ ] `global.imageRegistry` + `image.repository` in `chart/values.yaml`, `IMAGE` in the `Makefile` and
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
      `curl -s localhost:8080/ainsel-plugin.json | jq .id`,
      `curl -s localhost:8080/skills/hello/SKILL.md | head -3`, a `tools/list`
      against `/mcp` with a signed `X-Ainsel-Context-Token` (the hub asks as
      the plugin), and `curl -s "localhost:8080/api/hello?agent=builder"` with the
      same signed token, which
      must be `401 {"error":"missing credential"}`: standalone there is no
      caller to greet.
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
- [ ] Every `skills[]` entry still passes the limits (≤ 20 skills, a name that is
      a slug, a description ≤ 500 runes) and the binary still serves its path
      under 64 KiB — `CheckManifestRoutes` refuses to start when a declared path
      has nothing behind it.
- [ ] `mcp.audience` still names every tool the endpoint serves, with the
      audience each one should reach; an absent entry means `both`, which is a
      statement to make rather than a default to fall into. Tool descriptions
      still name no prefix — an operator's name and an agent's name are
      different strings, and one description serves both
      ([mcp.md](mcp.md)).
- [ ] `@ainsel/plugin-sdk@^1.1` still supports this manifest's `pluginApi`
      `"1.2"` caller-context contract, and the bundle still contains neither
      React nor the SDK ([ui.md](ui.md)).
- [ ] If the plugin lists anything of the caller's: the list goes through
      `POST /api/v1/plugin-context/visible`, and the copied
      `visibility_test.go` is in the suite and green
      ([backend.md](backend.md)).
- [ ] Your own docs say what the plugin creates through the API, and that an
      uninstall leaves it running ([packaging.md](packaging.md)).
- [ ] If the plugin manages agents: settings rows persist (not in memory), the
      reconcile pass is triggered by save/startup/manual and never by a timer,
      install records stamp a layout version, and the startup cutover deletes
      only resources a row tracks by id ([managed-agents.md](managed-agents.md)).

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
