{{- define "tcgp.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "tcgp.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" (include "tcgp.name" .) .Values.role | trunc 63 | trimSuffix "-" -}}
{{- end -}}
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

{{- define "tcgp.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "tcgp.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{- define "tcgp.containerPort" -}}
{{- if .Values.containerPort -}}
{{- .Values.containerPort -}}
{{- else -}}
{{- .Values.service.port -}}
{{- end -}}
{{- end -}}

{{- define "tcgp.defaultProbePath" -}}
{{- if eq .Values.role "frontend" -}}/healthz{{- else -}}/api/v1/health{{- end -}}
{{- end -}}

{{- define "tcgp.validateRole" -}}
{{- if not (has .Values.role (list "control-plane" "data-plane" "frontend")) -}}
{{- fail (printf "不支持的 role=%s，可选 control-plane|data-plane|frontend" .Values.role) -}}
{{- end -}}
{{- end -}}
