# One page of a tenant's cached-package OSV advisory summaries. Use
# cursor/limit (mirroring the API's own pagination) to fetch further
# pages, and has_more/next_cursor to know whether more exist.
data "kurra_security_advisories" "critical_npm" {
  tenant_id    = kurra_tenant.staging.id
  ecosystem    = "npm"
  min_severity = "critical"
  limit        = 50
}

output "critical_npm_advisory_count" {
  value = length(data.kurra_security_advisories.critical_npm.advisories)
}
