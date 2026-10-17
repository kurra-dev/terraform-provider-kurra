# The full RBAC permission-key catalog, i.e. the same registry
# kurra_role.permissions is validated against server-side. Not tenant-
# or org-scoped.
data "kurra_permissions" "this" {}

output "known_permission_keys" {
  value = [for p in data.kurra_permissions.this.permissions : p.key]
}
