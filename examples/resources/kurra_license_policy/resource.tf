# One per tenant, with the same PUT/GET/DELETE singleton shape as
# kurra_tenant_settings/kurra_org_settings, but with a typed schema.
resource "kurra_license_policy" "staging" {
  tenant_id = kurra_tenant.staging.id
  mode      = "deny"
  expressions = [
    "GPL-3.0-only",
    "AGPL-3.0-only",
  ]
}

# "allow" mode: only the listed expressions are permitted, everything
# else is blocked.
resource "kurra_license_policy" "prod" {
  tenant_id   = kurra_tenant.prod.id
  mode        = "allow"
  expressions = ["MIT", "Apache-2.0", "BSD-3-Clause"]

  # What to do with a package whose license cannot be read: "block" (the
  # default) or "allow".
  unknown_action = "block"
}

# Import with: terraform import kurra_license_policy.staging <tenant_id>
