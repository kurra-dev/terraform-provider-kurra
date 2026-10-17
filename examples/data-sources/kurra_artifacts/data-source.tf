# Searches a tenant's cached-artifact catalog, returning one row per package
# (ecosystem+name), not per version. Mirrors every filter the search
# endpoint supports; a not_* filter excludes rather than matches.
data "kurra_artifacts" "stale_npm_packages" {
  tenant_id       = kurra_tenant.staging.id
  ecosystem       = "npm"
  accessed_before = "2025-01-01T00:00:00Z"
  limit           = 100
}

output "stale_npm_package_names" {
  value = [for p in data.kurra_artifacts.stale_npm_packages.packages : p.name]
}
