resource "kurra_org_settings" "this" {
  organization_id = kurra_organization.this.id

  settings = jsonencode({
    default_severity_floor = "high"
  })
}
