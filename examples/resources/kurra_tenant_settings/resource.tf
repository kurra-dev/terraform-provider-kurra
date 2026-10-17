# Requires a provider "kurra" token belonging to this exact tenant; see
# the resource's own description for why org-scoped tokens don't work here.
resource "kurra_tenant_settings" "staging" {
  tenant_id = kurra_tenant.staging.id

  settings = jsonencode({
    npm_default_upstream = "off"
  })
}
