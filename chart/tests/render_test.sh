#!/usr/bin/env bash
# Render tests for the hello-world Helm chart.
#
# The chart has one rule that a plain `helm lint` cannot check: it must refuse
# to render at all without image.digest, because AInsel's Plugin resource pins
# the image by digest and a rendering with an empty digest would install a
# plugin that resolves to no image (or to a mutable tag). These tests pin that,
# the objects the chart is made of, and the names that have to agree across
# them.
#
# Usage: bash chart/tests/render_test.sh
set -euo pipefail

CHART_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIGEST="sha256:abc"
REPOSITORY="ghcr.io/ainsel-project/ainsel-plugin-template"

if ! command -v helm >/dev/null 2>&1; then
  echo "FAIL helm is required to render the chart" >&2
  exit 1
fi

pass() { printf 'PASS %s\n' "$1"; }
fail() {
  printf 'FAIL %s\n' "$1" >&2
  exit 1
}

# render renders the chart with the digest set; extra arguments (values flags,
# --set/--show-only) are passed through.
render() {
  helm template t "$CHART_DIR" --set "image.digest=${DIGEST}" "$@"
}

# --- (a) no digest: the render must fail loudly ------------------------------

if out="$(helm template t "$CHART_DIR" 2>&1)"; then
  fail "helm template without image.digest succeeded, expected it to fail"
fi
case "$out" in
*"image.digest is required"*) pass "render without image.digest fails with 'image.digest is required'" ;;
*) fail "helm template without image.digest failed for another reason: $out" ;;
esac

# --- (b) with a digest: every object renders as AInsel expects ---------------

out="$(render)"

for want in \
  'kind: Deployment' \
  'kind: Service' \
  'kind: NetworkPolicy' \
  'kind: Plugin' \
  'apiVersion: ainsel.dev/v1alpha1' \
  'name: hello-world' \
  "digest: ${DIGEST}" \
  'ainsel.dev/plugin: hello-world' \
  'path: /healthz' \
  'runAsNonRoot: true' \
  'readOnlyRootFilesystem: true' \
  '- ALL' \
  'name: http' \
  'value: "8080"'; do
  grep -qF -- "$want" <<<"$out" || fail "render output is missing '${want}'"
  pass "render output contains '${want}'"
done

# The image is pinned by digest, never by a mutable tag.
grep -Eq -- "^[[:space:]]*image: \"?${REPOSITORY}@${DIGEST}\"?$" <<<"$out" ||
  fail "render output does not pin the image to ${REPOSITORY}@${DIGEST}"
pass "render output pins the image to '${REPOSITORY}@${DIGEST}'"

# The Plugin CR is what AInsel proxies to, so its spec.service.name must be the
# name the Service actually gets -- a rename in either template breaks routing.
# `|| true` keeps a broken template in the failure message rather than exiting
# silently on the first bad render.
service_render="$(render --show-only templates/service.yaml || true)"
service_name="$(awk '/^metadata:/{meta=1; next} meta && /^  name: /{print $2; exit}' <<<"$service_render")"
[ -n "$service_name" ] || fail "could not read the Service name from the render"
service_port="$(awk '/^  ports:/{ports=1; next} ports && /^ +port: /{print $2; exit}' <<<"$service_render")"
[ -n "$service_port" ] || fail "could not read the Service port from the render"

plugin="$(render --show-only templates/plugin.yaml || true)"
plugin_service_name="$(awk '/^  service:/{svc=1; next} svc && /^    name: /{print $2; exit}' <<<"$plugin")"
[ "$plugin_service_name" = "$service_name" ] ||
  fail "Plugin CR references service name '${plugin_service_name}', the Service is named '${service_name}'"
pass "Plugin CR references the rendered Service name '${service_name}'"

plugin_service_port="$(awk '/^  service:/{svc=1; next} svc && /^    port: /{print $2; exit}' <<<"$plugin")"
[ "$plugin_service_port" = "$service_port" ] ||
  fail "Plugin CR references service port '${plugin_service_port}', the Service listens on '${service_port}'"
pass "Plugin CR references the rendered Service port '${service_port}'"

# approvedPermissions is optional on the CR: an empty list must be left out
# rather than rendered as an empty one.
if grep -q 'approvedPermissions' <<<"$plugin"; then
  fail "Plugin CR renders approvedPermissions when the list is empty"
fi
pass "Plugin CR omits empty approvedPermissions"

grep -qF 'approvedPermissions:' <(render --set 'plugin.approvedPermissions={invocations:read}') ||
  fail "Plugin CR drops approvedPermissions when one is set"
pass "Plugin CR renders approvedPermissions when set"

# Optional objects stay optional: switching them off removes them entirely.
if grep -q 'kind: Plugin' <(render --set plugin.create=false); then
  fail "plugin.create=false still renders the Plugin resource"
fi
pass "plugin.create=false omits the Plugin resource"

if grep -q 'kind: NetworkPolicy' <(render --set networkPolicy.enabled=false); then
  fail "networkPolicy.enabled=false still renders the NetworkPolicy"
fi
pass "networkPolicy.enabled=false omits the NetworkPolicy"

# The NetworkPolicy must admit the hub and nothing else, on the service port.
np="$(render --show-only templates/networkpolicy.yaml || true)"
grep -qF 'app.kubernetes.io/name: ainsel-hub-backend' <<<"$np" ||
  fail "NetworkPolicy does not allow the hub pod selector"
pass "NetworkPolicy allows ingress from the hub pod selector"
grep -qE -- "port: ${service_port}" <<<"$np" ||
  fail "NetworkPolicy does not restrict ingress to the service port"
pass "NetworkPolicy restricts ingress to the service port ${service_port}"

# --- (c) the chart lints -----------------------------------------------------

if ! lint_out="$(helm lint "$CHART_DIR" --set "image.digest=${DIGEST}" 2>&1)"; then
  fail "helm lint failed: ${lint_out}"
fi
pass "helm lint passes with image.digest set"

printf '\nAll chart render checks passed.\n'
