# Gate count/for_each on enterprise resources in a mixed OSS/enterprise
# configuration.
data "kurra_entitlements" "this" {
  organization_id = kurra_organization.this.id
}

resource "kurra_role" "release_manager" {
  count = data.kurra_entitlements.this.custom_roles ? 1 : 0

  tenant_id   = kurra_tenant.staging.id
  name        = "release-manager"
  permissions = ["upstreams:read", "upstreams:write"]
}
