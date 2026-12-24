{{- define "shevek.fullname" -}}
{{- if contains .Chart.Name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name .Chart.Name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{- define "shevek.labels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{- define "shevek.selector" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "shevek.image" -}}
{{- $default := ternary "ghcr.io/dhc-ch/shevek" "ghcr.io/dhc-ch/shevek-all-in-one" .Values.containerGroups.rbac -}}
{{ .Values.image.repository | default $default }}:{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end -}}

{{- define "shevek.agentImage" -}}
{{ .Values.agent.image.repository }}:{{ .Values.agent.image.tag | default .Values.image.tag | default .Chart.AppVersion }}
{{- end -}}

{{- define "shevek.serviceAccount" -}}
{{- if .Values.serviceAccount.create -}}
{{ .Values.serviceAccount.name | default (include "shevek.fullname" .) }}
{{- else -}}
{{ .Values.serviceAccount.name | default "default" }}
{{- end -}}
{{- end -}}

{{/* The generated secret: master key, admin password, bundled database. */}}
{{- define "shevek.secret" -}}
{{ include "shevek.fullname" . }}-secrets
{{- end -}}

{{- define "shevek.serviceURL" -}}
http://{{ include "shevek.fullname" . }}.{{ .Release.Namespace }}.svc:{{ .Values.service.port }}
{{- end -}}

{{/* The environment of Shevek's containers: database, keys, and this chart's settings. */}}
{{- define "shevek.env" -}}
- name: SHEVEK_DATABASE_URL
  valueFrom:
    secretKeyRef:
      {{- if .Values.postgresql.bundled }}
      name: {{ include "shevek.secret" . }}
      key: database-url
      {{- else }}
      name: {{ required "postgresql.external.existingSecret is required without the bundled PostgreSQL" .Values.postgresql.external.existingSecret }}
      key: {{ .Values.postgresql.external.key | default "url" }}
      {{- end }}
- name: SHEVEK_SECRET_KEY
  valueFrom:
    secretKeyRef:
      name: {{ .Values.secretKey.existingSecret | default (include "shevek.secret" .) }}
      key: secret-key
- name: SHEVEK_CONTAINER_RUNTIME
  value: {{ .Values.containerRuntime | quote }}
- name: SHEVEK_DEFAULT_EE_IMAGE
  value: {{ .Values.defaultExecutionEnvironment | quote }}
- name: SHEVEK_JOB_PODS
  value: {{ .Values.containerGroups.rbac | quote }}
- name: SHEVEK_SHIM_IMAGE
  value: {{ include "shevek.image" . | quote }}
- name: SHEVEK_SERVICE_URL
  value: {{ include "shevek.serviceURL" . | quote }}
- name: SHEVEK_BASE_URL
  {{- if .Values.ingress.enabled }}
  value: {{ printf "%s://%s" (ternary "https" "http" (gt (len .Values.ingress.tls) 0)) .Values.ingress.host | quote }}
  {{- else }}
  value: {{ include "shevek.serviceURL" . | quote }}
  {{- end }}
{{- with .Values.env }}
{{ toYaml . }}
{{- end }}
{{- end -}}
