# Release

Publishing is one action: push a semver tag. `.github/workflows/release.yml`
builds the image, signs it keyless, pushes image and chart, and prints the
digest you deploy with. `.github/workflows/ci.yml` runs the same gates on every
push to `main` and every PR (vet, Go tests, UI build + tests, chart render
tests, image build — built, never pushed).

## Tagging

```bash
git tag v1.2.3 && git push origin v1.2.3
```

The `v` prefix is dropped, so the image tag, the chart version and the chart's
appVersion all read `1.2.3`. Before tagging, bump the version in
`ainsel-plugin.json` — that is the version the hub shows and your API and MCP
endpoint report; `Chart.yaml`'s own version is overridden at package time.
Then work through [checklist.md](checklist.md).

## What release.yml does, in order

1. **Build and push the image** to `ghcr.io/…` (name from the `IMAGE` env —
   rename it with your plugin) with tags `<version>`, `<major>.<minor>`,
   `<major>`, via buildx.
2. **Sign it** — `cosign sign --yes "$IMAGE@$DIGEST"`. *Keyless*: the runner's
   GitHub OIDC identity is the signing identity (`id-token: write`), so there
   is no private key to keep or rotate. The signature carries the workflow
   identity — repo + `release.yml@refs/tags/v…` — as a certificate.
3. **Package the chart** with `--version`/`--app-version` from the tag; the
   chart name is read from `Chart.yaml`, so renaming the chart needs no
   workflow edit.
4. **Push the chart** to `oci://ghcr.io/…/charts`.
5. **Print the release record** in the job summary: image at
   `IMAGE@DIGEST`, chart location, and a ready-to-paste `helm install` command
   with `--set image.digest=…`.

## The digest is the deliverable

The digest signed in step 2 is the build output of step 1 — the same string the
summary prints. Deploy by it, never by tag:

```bash
helm install <plugin-id> oci://ghcr.io/<org>/charts/<chart> \
  --version 1.2.3 \
  --set image.repository=ghcr.io/<org>/<image> \
  --set image.digest=sha256:…
```

Tags are for humans; AInsel trusts digests (see
[packaging.md](packaging.md)) — the signature covers exactly what runs.

## Verifying a signature

Keyless verification checks the certificate against the workflow identity, not
a key you hold:

```bash
cosign verify \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity-regexp '^https://github.com/<org>/<repo>/\.github/workflows/release\.yml@refs/tags/v' \
  <image>@<digest>
```

## Who trusts it

The `cosign verify` above is one side; AInsel's side is configured, not
hardcoded. The operator verifies the same keyless identity against a list of
trusted issuers and subject patterns, in AInsel's own values — and
`plugins.requireSignature` defaults to **true**, so a signed release is accepted
and an unsigned one is rejected:

```yaml
plugins:
  signing:
    keyless:
      - issuer: https://token.actions.githubusercontent.com
        subjectRegExp: ^https://github.com/<org>/<repo>/\.github/workflows/release\.yml@refs/tags/v.*$
```

That regexp is the identity from step 2: this repo, this workflow, a tag
starting `v`. Name your own org and repo in it, and keep it narrow — an issuer
plus a loose pattern trusts every workflow in every repo that can reach that
issuer. `plugins.signing.keys` is the alternative for a key you hold.

`plugins.requireSignature: false` turns the check off entirely, which is why it
is not a dev setting: with the default `true` and no identity named here, nothing
verifies and no plugin becomes Ready — the fix is the block above, not the switch
below it.

Nothing on the release side changes for a target install: the pipeline signs from
the first tag, and the identity it stamps is the one the values above name
([getting-started.md](getting-started.md)).
