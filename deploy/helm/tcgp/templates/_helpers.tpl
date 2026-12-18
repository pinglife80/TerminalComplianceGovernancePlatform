{{- define "tcgp.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tcgp.fullname" -}}
{{- printf "%s-%s" (include "tcgp.name" .) .Values.role | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tcgp.labels" -}}
app.kubernetes.io/name: {{ include "tcgp.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
tcgp.io/role: {{ .Values.role }}
{{- end -}}

{{- define "tcgp.selectorLabels" -}}
app.kubernetes.io/name: {{ include "tcgp.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}
