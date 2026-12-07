{{/* Name must be <release>-<chart>: the worker looks the Deployment up by that name. */}}
{{- define "e2e-app.fullname" -}}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
