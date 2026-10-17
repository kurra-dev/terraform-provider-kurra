# A tenant's per-ecosystem request/cache/bytes-served counters.
data "kurra_usage" "staging" {
  tenant_id = kurra_tenant.staging.id
}

output "staging_bytes_served_by_ecosystem" {
  value = { for u in data.kurra_usage.staging.usage : u.ecosystem => u.bytes_served }
}
