# 基础设施声明骨架（云厂商无关）。
# 目标 provider（云/机房）确定后，在此目录外新增根模块引用本模块变量与输出，
# 实现网络、计算/K8s、数据库、Kafka、对象存储 WORM、KMS/Vault 与 Argo CD 接入。
# 本模块仅保留可校验的接口与计划数据，不手工创建生产资源（STD-OPS-001 §6）。

locals {
  topology = {
    platform_name   = var.platform_name
    environment     = var.environment
    deployment_mode = var.deployment_mode
    region_ids      = var.region_ids
    compose_single_host = var.deployment_mode == "D"
    k3s_single_node     = var.deployment_mode == "E"
    ha_required         = contains(["A", "B", "C"], var.deployment_mode)
  }

  security_baseline = {
    tls_min_version              = "1.3"
    mTLS_internal_default        = true
    audit_hot_retention_days     = 180
    audit_archive_retention_years = var.object_storage.archive_retention_years
    l3_plaintext_out_of_region   = false
    forbid_fake_kms_in_production = true
  }

  endpoints = {
    center_endpoint = var.center_endpoint
    region_endpoints = var.region_endpoints
  }
}

# 仅记录基础设施接口计划，不绑定任何云/机房 provider；目标根模块可将其转为实际资源。
resource "terraform_data" "infrastructure_contract" {
  input = {
    topology          = local.topology
    security_baseline = local.security_baseline
    endpoints         = local.endpoints
    database          = var.database
    kafka             = var.kafka
    object_storage    = var.object_storage
    kms               = var.kms
    kubernetes        = var.kubernetes
    compose_hosts     = var.compose_hosts
    tags              = var.tags
  }
}
