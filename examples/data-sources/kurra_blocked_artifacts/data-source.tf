# Packages kurra's gates are refusing right now: advisories, license policy,
# typosquat reputation, minimum release age, signatures and so on.
data "kurra_blocked_artifacts" "active" {
  tenant_id = kurra_tenant.staging.id
  status    = "active"
  limit     = 100
}

output "blocked_by_advisory" {
  value = [
    for a in data.kurra_blocked_artifacts.active.artifacts :
    "${a.ecosystem}:${a.name}@${a.version} (${a.block_count} refused)"
    if a.gate == "advisory"
  ]
}

# Filters take comma-separated lists. More than one page: pass next_cursor
# back as cursor.
data "kurra_blocked_artifacts" "npm_license_or_age" {
  tenant_id = kurra_tenant.staging.id
  ecosystem = "npm"
  gate      = "license,min_age"
  q         = "lodash"
}
