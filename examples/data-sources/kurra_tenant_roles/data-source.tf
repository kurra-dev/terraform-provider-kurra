# Every system role plus the tenant's custom roles, read with an
# organization-level token from any tenant (or none).
data "kurra_tenant_roles" "staging" {
  organization_id = kurra_organization.this.id
  tenant_id       = kurra_tenant.staging.id
}

locals {
  staging_role_ids = { for r in data.kurra_tenant_roles.staging.roles : r.name => r.id }
}

# Roles nobody holds, candidates for clean-up.
output "unused_custom_roles" {
  value = [for r in data.kurra_tenant_roles.staging.roles : r.name if !r.is_system && r.member_count == 0 && r.token_count == 0]
}
