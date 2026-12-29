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

{{- define "tcgp.defaultMetricsPath" -}}
{{- if eq .Values.role "control-plane" -}}/actuator/prometheus{{- else -}}/metrics{{- end -}}
{{- end -}}

{{- define "tcgp.validateRole" -}}
{{- if not (has .Values.role (list "control-plane" "data-plane" "frontend" "algorithm")) -}}
{{- fail (printf "不支持的 role=%s，可选 control-plane|data-plane|frontend|algorithm" .Values.role) -}}
{{- end -}}
{{- end -}}

{{- define "tcgp.validateRelease" -}}
{{- include "tcgp.validateRole" . -}}
{{- $profile := .Values.deploymentProfile -}}
{{- if not (has $profile (list "development" "staging" "production")) -}}
{{- fail (printf "不支持的 deploymentProfile=%s，可选 development|staging|production" $profile) -}}
{{- end -}}
{{- $tag := .Values.image.tag | default .Chart.AppVersion -}}
{{- if eq $tag "latest" -}}
{{- fail "禁止使用 latest 镜像标签" -}}
{{- end -}}
{{- if and (ne $profile "development") (not .Values.image.digest) -}}
{{- fail (printf "%s profile 必须为 %s 设置 image.digest；禁止回退到 tag" $profile .Values.role) -}}
{{- end -}}
{{- if and .Values.image.digest (not (regexMatch "^sha256:[0-9a-f]{64}$" .Values.image.digest)) -}}
{{- fail (printf "%s image.digest 必须是 sha256:<64 位小写十六进制>" .Values.role) -}}
{{- end -}}
{{- if .Values.migrations.enabled -}}
{{- if or (eq .Values.role "frontend") (eq .Values.role "algorithm") -}}
{{- fail (printf "%s 不得启用数据库迁移" .Values.role) -}}
{{- end -}}
{{- if eq .Values.migrations.image.tag "latest" -}}
{{- fail "迁移镜像禁止使用 latest 标签" -}}
{{- end -}}
{{- if and (ne $profile "development") (not .Values.migrations.image.digest) -}}
{{- fail (printf "%s profile 启用迁移时必须设置 migrations.image.digest" $profile) -}}
{{- end -}}
{{- if and .Values.migrations.image.digest (not (regexMatch "^sha256:[0-9a-f]{64}$" .Values.migrations.image.digest)) -}}
{{- fail "migrations.image.digest 必须是 sha256:<64 位小写十六进制>" -}}
{{- end -}}
{{- end -}}
{{- if and .Values.detectionRules.enabled (ne .Values.role "data-plane") -}}
{{- fail "detectionRules 仅适用于 data-plane" -}}
{{- end -}}
{{- /* G-09：algorithm 角色以签名密钥与持久注册表运行，不提供指标端点。 */ -}}
{{- if eq .Values.role "algorithm" -}}
{{- if and (ne $profile "development") (not .Values.existingSecret) -}}
{{- fail (printf "%s profile algorithm 必须配置 existingSecret（提供 BEHAVIOR_SIGNING_KEY）" $profile) -}}
{{- end -}}
{{- if and (eq $profile "production") (not .Values.registry.existingClaim) -}}
{{- fail "生产 algorithm 必须配置 registry.existingClaim 持久化模型注册表" -}}
{{- end -}}
{{- if not .Values.registry.mountPath -}}
{{- fail "algorithm 必须配置 registry.mountPath" -}}
{{- end -}}
{{- end -}}
{{- if .Values.training.enabled -}}
{{- if ne .Values.role "algorithm" -}}
{{- fail "training 仅适用于 algorithm" -}}
{{- end -}}
{{- if not .Values.training.existingConfigMap -}}
{{- fail "启用 training 必须配置 training.existingConfigMap" -}}
{{- end -}}
{{- if not .Values.existingSecret -}}
{{- fail "启用 training 必须配置 existingSecret（提供 BEHAVIOR_SIGNING_KEY）" -}}
{{- end -}}
{{- if not .Values.training.schedule -}}
{{- fail "training.schedule 不能为空" -}}
{{- end -}}
{{- end -}}
{{- if eq .Values.role "control-plane" -}}
{{- $dataPlaneURL := get .Values.config "DATA_PLANE_URL" | default "" -}}
{{- if eq $profile "production" -}}
{{- if not $dataPlaneURL -}}
{{- fail "生产 control-plane 必须显式配置跨集群 HTTPS config.DATA_PLANE_URL" -}}
{{- end -}}
{{- if not (regexMatch "^https://" $dataPlaneURL) -}}
{{- fail "生产 DATA_PLANE_URL 必须使用跨集群 HTTPS 入口，不得使用集群内明文地址" -}}
{{- end -}}
{{- if or (contains ".svc" $dataPlaneURL) (regexMatch "^https://[a-z0-9-]+(:[0-9]+)?(/|$)" $dataPlaneURL) -}}
{{- fail "生产 DATA_PLANE_URL 不得引用另一集群不可达的 ClusterIP Service 名称" -}}
{{- end -}}
{{- else if eq $profile "staging" -}}
{{- if not (regexMatch "^https?://" $dataPlaneURL) -}}
{{- fail "单集群 staging 必须显式配置 config.DATA_PLANE_URL" -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- if .Values.serviceMonitor.enabled -}}
{{- if or (eq .Values.role "frontend") (eq .Values.role "algorithm") -}}
{{- fail (printf "%s 不提供指标端点，不得启用 serviceMonitor" .Values.role) -}}
{{- end -}}
{{- if not .Values.serviceMonitor.interval -}}
{{- fail "serviceMonitor.interval 不能为空" -}}
{{- end -}}
{{- if not .Values.serviceMonitor.scrapeTimeout -}}
{{- fail "serviceMonitor.scrapeTimeout 不能为空" -}}
{{- end -}}
{{- end -}}
{{- if .Values.autoscaling.enabled -}}
{{- if lt (.Values.autoscaling.maxReplicas | int) (.Values.autoscaling.minReplicas | int) -}}
{{- fail "autoscaling.maxReplicas 不得小于 minReplicas" -}}
{{- end -}}
{{- if and (eq $profile "production") (ne .Values.role "frontend") (not .Values.autoscaling.metrics) -}}
{{- fail "生产后端 HPA 必须在 autoscaling.metrics 中配置业务指标" -}}
{{- end -}}
{{- end -}}
{{- if and .Values.podDisruptionBudget.minAvailable .Values.podDisruptionBudget.maxUnavailable -}}
{{- fail "PDB 的 minAvailable 与 maxUnavailable 只能配置一个" -}}
{{- end -}}
{{- if eq $profile "production" -}}
{{- if and .Values.autoscaling.enabled (not .Values.podDisruptionBudget.enabled) -}}
{{- fail "生产启用 HPA 时必须同时启用 PDB" -}}
{{- end -}}
{{- if and (or .Values.autoscaling.enabled (gt (.Values.replicaCount | int) 1)) (not .Values.topologySpreadConstraints) -}}
{{- fail "生产多副本必须配置 topologySpreadConstraints" -}}
{{- end -}}
{{- if and .Values.networkPolicy.enabled (not .Values.networkPolicy.egress) -}}
{{- fail "生产 NetworkPolicy 必须显式配置必要 egress" -}}
{{- end -}}
{{- /* NFR-SEC-01 / G-11：生产入口必须启用 TLS，内部链路身份校验不得关闭。 */ -}}
{{- if and .Values.ingress.enabled (not .Values.ingress.tls) -}}
{{- fail "生产 profile 启用 Ingress 时必须配置 ingress.tls" -}}
{{- end -}}
{{- if and (eq .Values.role "frontend") (not .Values.ingress.enabled) -}}
{{- fail "生产 frontend 必须启用 Ingress 并配置 TLS" -}}
{{- end -}}
{{- if and (hasKey .Values.config "TCGP_SECURITY_TRUSTED_HEADERS_ENABLED") (eq (lower (toString (get .Values.config "TCGP_SECURITY_TRUSTED_HEADERS_ENABLED"))) "true") -}}
{{- fail "生产 profile 禁止启用测试身份请求头 TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true" -}}
{{- end -}}
{{- if and (hasKey .Values.config "TCGP_SECURITY_API_KEY_REQUIRE_MTLS") (eq (lower (toString (get .Values.config "TCGP_SECURITY_API_KEY_REQUIRE_MTLS"))) "false") -}}
{{- fail "生产 profile 禁止关闭 API Key mTLS 校验" -}}
{{- end -}}
{{- if and (hasKey .Values.config "AUTH_API_KEY_REQUIRE_MTLS") (eq (lower (toString (get .Values.config "AUTH_API_KEY_REQUIRE_MTLS"))) "false") -}}
{{- fail "生产 profile 禁止关闭 API Key mTLS 校验" -}}
{{- end -}}
{{- if and (has .Values.role (list "control-plane" "data-plane")) (not .Values.internalMtls.enabled) -}}
{{- fail (printf "生产 profile %s 必须启用 internalMtls（内部 mTLS + API Key 认证不得关闭）" .Values.role) -}}
{{- end -}}
{{- if eq .Values.role "control-plane" -}}
{{- if and (hasKey .Values.config "TCGP_NODE_REQUIRE_MTLS") (eq (lower (toString (get .Values.config "TCGP_NODE_REQUIRE_MTLS"))) "false") -}}
{{- fail "生产 profile 禁止关闭节点 mTLS 校验" -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- if .Values.internalMtls.enabled -}}
{{- if not (has .Values.role (list "control-plane" "data-plane")) -}}
{{- fail (printf "internalMtls 仅适用于 control-plane 或 data-plane，当前 role=%s" .Values.role) -}}
{{- end -}}
{{- if not .Values.internalMtls.existingSecret -}}
{{- fail "启用 internalMtls 必须配置 internalMtls.existingSecret" -}}
{{- end -}}
{{- if not .Values.internalMtls.mountPath -}}
{{- fail "启用 internalMtls 必须配置 internalMtls.mountPath" -}}
{{- end -}}
{{- if or (lt (int .Values.internalMtls.port) 1) (gt (int .Values.internalMtls.port) 65535) -}}
{{- fail "internalMtls.port 必须在 1-65535" -}}
{{- end -}}
{{- if eq (int .Values.internalMtls.port) (int (include "tcgp.containerPort" .)) -}}
{{- fail "internalMtls.port 不得与业务容器端口相同" -}}
{{- end -}}
{{- if eq .Values.role "data-plane" -}}
{{- $controlPlaneURL := .Values.internalMtls.controlPlaneURL | default "" -}}
{{- if not $controlPlaneURL -}}
{{- fail "数据面启用 internalMtls 必须配置 internalMtls.controlPlaneURL（A/B/C 跨集群为可达 mTLS 入口，E 单集群为 https://tcgp-control-plane:8443）" -}}
{{- end -}}
{{- if not (regexMatch "^https://" $controlPlaneURL) -}}
{{- fail "internalMtls.controlPlaneURL 必须使用 HTTPS" -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
