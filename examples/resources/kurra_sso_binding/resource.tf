# Everyone in the "platform" group becomes a publisher in staging and a reader
# in prod. One binding grants one tenant, so a value that reaches two tenants
# takes two bindings.
resource "kurra_sso_binding" "platform_staging" {
  organization_id = kurra_organization.this.id
  connection_id   = kurra_sso_connection.okta.id
  attribute       = "groups"
  value           = "platform"
  tenant_id       = kurra_tenant.staging.id
  role            = "publisher"
}

resource "kurra_sso_binding" "platform_prod" {
  organization_id = kurra_organization.this.id
  connection_id   = kurra_sso_connection.okta.id
  attribute       = "groups"
  value           = "platform"
  tenant_id       = kurra_tenant.prod.id
  role            = "reader"
}

# The catch-all: everyone else who signs in through Okta becomes a reader in
# staging. Without one, a sign-in that matches no binding of a tenant gets no
# access to it.
resource "kurra_sso_binding" "everyone_staging" {
  organization_id = kurra_organization.this.id
  connection_id   = kurra_sso_connection.okta.id
  tenant_id       = kurra_tenant.staging.id
  role            = "reader"
}

# Import with: terraform import kurra_sso_binding.platform_staging <organization_id>/<connection_id>/<binding_id>
