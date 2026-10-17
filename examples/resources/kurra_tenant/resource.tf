resource "kurra_tenant" "staging" {
  organization_id = kurra_organization.this.id
  name            = "Staging"
  slug            = "staging"
}

# The slug is optional: kurra derives one from the name. grant_creator adds
# the calling user to the new tenant with a system role.
resource "kurra_tenant" "prod" {
  organization_id = kurra_organization.this.id
  name            = "Production"
  grant_creator   = "admin"
}

# Destroying a tenant is a soft delete on kurra (its data is kept), and kurra
# refuses to delete the tenant the calling token itself belongs to.
#
# Import with: terraform import kurra_tenant.staging <organization_id>/<tenant_id>
