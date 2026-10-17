# The only resource in this provider with a real in-place update, since kurra's
# PUT replaces the permission set wholesale.
resource "kurra_role" "release_manager" {
  tenant_id   = kurra_tenant.staging.id
  name        = "release-manager"
  description = "Can manage upstreams and credentials, read-only on tokens."
  permissions = [
    "upstreams:read",
    "upstreams:write",
    "credentials:read",
    "credentials:write",
    "tokens:read",
  ]
}

# Import with: terraform import kurra_role.release_manager <tenant_id>/<role_id>
