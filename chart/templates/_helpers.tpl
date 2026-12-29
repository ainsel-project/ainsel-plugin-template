{{/*
Plugin id, the value of the manifest's `id` at the repo root. It is hardcoded
here because Helm cannot read ainsel-plugin.json; rename it together with the
manifest when copying this template. It is both the Plugin resource's name and
the label AInsel keys a plugin's objects by.
*/}}
{{- define "hello-world.pluginId" -}}
hello-world
{{- end -}}

{{/*
Chart name, overridable for the rare case of two installs of one chart.
*/}}
{{- define "hello-world.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Fully qualified release-scoped name for the objects that are not the Plugin
resource (which must be named exactly the plugin id).
*/}}
{{- define "hello-world.fullname" -}}
{{- $name := include "hello-world.name" . -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{/*
Common labels. `ainsel.dev/plugin` is what identifies the objects as belonging
to this plugin, the rest are the Kubernetes recommended labels.
*/}}
{{- define "hello-world.labels" -}}
app.kubernetes.io/name: {{ include "hello-world.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: plugin
app.kubernetes.io/part-of: ainsel
app.kubernetes.io/managed-by: {{ .Release.Service }}
ainsel.dev/plugin: {{ include "hello-world.pluginId" . }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version | replace "+" "_" }}
{{- end -}}

{{/*
Selector labels. Kept free of the chart version so an upgrade never changes
a selector, and used both by the Deployment and by the NetworkPolicy, which has
to keep selecting the pods after a version bump. The label AInsel selects plugin
pods by is deliberately not here -- see hello-world.podLabels.
*/}}
{{- define "hello-world.selectorLabels" -}}
app.kubernetes.io/name: {{ include "hello-world.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
ainsel.dev/plugin: {{ include "hello-world.pluginId" . }}
{{- end -}}

{{/*
Labels for the pods themselves: the common labels plus ainsel.io/plugin, which is
what marks a pod as a plugin for AInsel. AInsel's own NetworkPolicy selects on it
and admits the hub backend and the event-source-gateway operator to the service
port, so a pod without the label gets no traffic at all. It is a pod label only:
a selector cannot change once the Deployment exists.
*/}}
{{- define "hello-world.podLabels" -}}
{{ include "hello-world.labels" . }}
ainsel.io/plugin: "true"
{{- end -}}

{{/*
The image repository the Deployment and the Plugin resource both name, composed
from global.imageRegistry and image.repository by the rule AInsel's own chart
uses (`ainsel.image`): the registry is prefixed unless it is empty, the
repository already starts with it, or the repository's first path segment looks
like a registry host (contains "." or ":", or is "localhost"). The digest is
added by the callers, which also enforce that it is set.
*/}}
{{- define "hello-world.imageRepository" -}}
{{- $repo := .Values.image.repository | default "" -}}
{{- $global := .Values.global | default dict -}}
{{- $registry := $global.imageRegistry | default "" -}}
{{- if and $registry $repo -}}
{{-   $first := splitList "/" $repo | first -}}
{{-   $looksLikeRegistry := or (contains "." $first) (contains ":" $first) (eq $first "localhost") -}}
{{-   if and (not $looksLikeRegistry) (not (hasPrefix (printf "%s/" $registry) $repo)) -}}
{{-     $repo = printf "%s/%s" $registry $repo -}}
{{-   end -}}
{{- end -}}
{{- $repo -}}
{{- end -}}
