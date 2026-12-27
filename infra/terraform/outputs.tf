output "topology_plan" {
  description = "部署形态与区域拓扑计划"
  value       = local.topology
}

output "security_baseline" {
  description = "安全与数据主权基线（TLS 1.3/mTLS/审计留存/L3 不出域/生产禁 fake KMS）"
  value       = local.security_baseline
}

output "endpoints" {
  description = "控制面与区域数据面入口"
  value       = local.endpoints
}

output "infrastructure_contract" {
  description = "传递给 provider 根模块的基础设施契约"
  value       = terraform_data.infrastructure_contract.output
}
