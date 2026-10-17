data "kurra_delivery_capabilities" "this" {}

locals {
  npm_mirror = one([
    for c in data.kurra_delivery_capabilities.this.capabilities : c
    if c.ecosystem == "npm" && c.kind == "mirror"
  ])
}

# Only ask for redirect delivery where the registry kind supports it (and the
# tenant's bucket can presign: see kurra_bucket's can_presign).
resource "kurra_registry" "npm" {
  tenant_id    = kurra_tenant.staging.id
  ecosystem    = "npm"
  kind         = "mirror"
  slug         = "npmjs"
  upstream_url = "https://registry.npmjs.org"
  settings = jsonencode({
    delivery_mode = local.npm_mirror.redirect && kurra_bucket.this.can_presign ? "redirect" : "proxy"
  })
}

# Read these before choosing redirect:
output "npm_redirect_warnings" {
  value = local.npm_mirror.warnings
}
