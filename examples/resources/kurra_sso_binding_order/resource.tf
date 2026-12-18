# Someone in both "platform-admins" and "platform" signs in to staging as an
# admin: the first matching binding wins. List every explicit binding the
# tenant has on the connection, exactly once; its catch-all always comes last.
resource "kurra_sso_binding" "platform_admins" {
  organization_id = kurra_organization.this.id
  connection_id   = kurra_sso_connection.okta.id
  attribute       = "groups"
  value           = "platform-admins"
  tenant_id       = kurra_tenant.staging.id
  role            = "admin"
}

resource "kurra_sso_binding" "platform" {
  organization_id = kurra_organization.this.id
  connection_id   = kurra_sso_connection.okta.id
  attribute       = "groups"
  value           = "platform"
  tenant_id       = kurra_tenant.staging.id
  role            = "publisher"
}

resource "kurra_sso_binding_order" "staging" {
  organization_id = kurra_organization.this.id
  connection_id   = kurra_sso_connection.okta.id
  tenant_id       = kurra_tenant.staging.id
  binding_ids = [
    kurra_sso_binding.platform_admins.id,
    kurra_sso_binding.platform.id,
  ]
}

# Import with: terraform import kurra_sso_binding_order.staging <organization_id>/<connection_id>/<tenant_id>
