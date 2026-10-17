# Everyone in the "platform" group becomes a publisher in staging and a reader
# in prod. One rule grants one tenant, so a value that reaches two tenants
# takes two rules.
resource "kurra_sso_mapping_rule" "platform_staging" {
  organization_id = kurra_organization.this.id
  connection_id   = kurra_sso_connection.okta.id
  attribute       = "groups"
  value           = "platform"
  tenant_id       = kurra_tenant.staging.id
  role            = "publisher"
}

resource "kurra_sso_mapping_rule" "platform_prod" {
  organization_id = kurra_organization.this.id
  connection_id   = kurra_sso_connection.okta.id
  attribute       = "groups"
  value           = "platform"
  tenant_id       = kurra_tenant.prod.id
  role            = "reader"
}

# Import with: terraform import kurra_sso_mapping_rule.platform_staging <organization_id>/<connection_id>/<rule_id>
