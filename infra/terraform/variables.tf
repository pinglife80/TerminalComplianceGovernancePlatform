# 云厂商无关的基础设施接口变量（ADR-0008/0009/0010、D1、STD-OPS-001 §6）。
# 具体云/机房 provider 在选定目标形态后通过独立根模块注入，本目录不绑定 provider。

variable "platform_name" {
  description = "平台实例名称，用于资源命名与输出标识"
  type        = string
  default     = "tcgp"
}

variable "deployment_mode" {
  description = "部署形态：A=中心托管+区域托管，B=全自建 HA，C=中心托管+区域 K3s，D=Compose 单机，E=K3s 单节点"
  type        = string
  default     = "E"
  validation {
    condition     = contains(["A", "B", "C", "D", "E"], var.deployment_mode)
    error_message = "deployment_mode 必须为 A/B/C/D/E 之一"
  }
}

variable "environment" {
  description = "环境标识（如 dev/staging/prod）"
  type        = string
  default     = "staging"
}

variable "region_ids" {
  description = "逻辑区域标识列表；中心控制面与各区域数据面独立部署"
  type        = list(string)
  default     = ["region-1"]
  validation {
    condition     = length(var.region_ids) > 0
    error_message = "至少需要一个逻辑区域"
  }
}

variable "center_endpoint" {
  description = "中心控制面入口地址（由环境注入，不写入仓库）"
  type        = string
  default     = ""
}

variable "region_endpoints" {
  description = "区域数据面入口地址映射（region_id => URL）"
  type        = map(string)
  default     = {}
}

variable "database" {
  description = "PostgreSQL 与连接池基线参数（A/B/C 由托管或自建 provider 注入，D/E 单机按 ADR-0010 风险接受）"
  type = object({
    host                     = string
    port                     = number
    ssl_mode                 = string
    connection_pool_size     = number
    backup_retention_days    = number
    rpo_minutes              = number
    rto_minutes              = number
  })
  default = {
    host                  = ""
    port                  = 5432
    ssl_mode              = "require"
    connection_pool_size  = 10
    backup_retention_days = 30
    rpo_minutes           = 5
    rto_minutes           = 30
  }
}

variable "kafka" {
  description = "Kafka 集群与保留参数（A/B/C 托管或自建，C/D/E 按形态选择）"
  type = object({
    bootstrap_servers = string
    topic             = string
    partitions        = number
    replication_factor = number
    retention_days    = number
    tls_enabled       = bool
    sasl_enabled      = bool
  })
  default = {
    bootstrap_servers  = ""
    topic              = "detected.results"
    partitions         = 64
    replication_factor = 1
    retention_days     = 7
    tls_enabled        = true
    sasl_enabled       = false
  }
}

variable "object_storage" {
  description = "审计 WORM 归档对象存储接口（真实桶与保留策略由目标环境提供）"
  type = object({
    bucket                  = string
    endpoint                = string
    object_lock_mode        = string
    archive_retention_years = number
    versioning_enabled      = bool
  })
  default = {
    bucket                  = ""
    endpoint                = ""
    object_lock_mode        = "COMPLIANCE"
    archive_retention_years = 3
    versioning_enabled      = true
  }
}

variable "kms" {
  description = "外部 KMS/Vault 接口（生产必须使用外部实现，禁止 fake/local）"
  type = object({
    provider  = string
    address   = string
    key_id    = string
    tenant_key_prefix = string
  })
  default = {
    provider          = "vault"
    address           = ""
    key_id            = ""
    tenant_key_prefix = "tcgp/tenant/"
  }
}

variable "kubernetes" {
  description = "Kubernetes/K3s 目标集群参数（D 形态可为空）"
  type = object({
    kubeconfig_path    = string
    namespace          = string
    ingress_host       = string
    ingress_class      = string
    cert_issuer        = string
    network_policy     = bool
    topology_spread    = bool
  })
  default = {
    kubeconfig_path = ""
    namespace       = "tcgp"
    ingress_host    = ""
    ingress_class   = "nginx"
    cert_issuer     = ""
    network_policy  = true
    topology_spread = true
  }
}

variable "compose_hosts" {
  description = "Compose D 或 K3s E 单机目标主机（由目标环境注入，不写入仓库）"
  type = list(object({
    name       = string
    address    = string
    ssh_user   = string
    ssh_key    = string
    roles      = list(string)
  }))
  default = []
}

variable "tags" {
  description = "通用标签"
  type        = map(string)
  default     = {}
}
